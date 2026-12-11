package gitrepo

import (
	"context"
	"sync"
	"time"

	"dockduck/internal/config"
)

// parallel is how many repositories are read at once (measured: 43 repos in 62 ms).
const parallel = 8

// listTTL is how long the list of repository folders is reused; the status of each
// repository is always read fresh.
const listTTL = 30 * time.Second

// Service reads the repositories below the configured roots.
type Service struct {
	Store *config.Store
	Git   Git
	// Path returns the PATH writes and commit hooks run with (the user's login-shell
	// PATH, shared with the Packages tab). nil = the server's own.
	Path func(context.Context) string

	mu    sync.Mutex
	found []Found
	// fetchErr: the last Fetch all error per repository (shown as "fetch failed")
	fetchErr map[string]string
	key      string
	at       time.Time
	now      func() time.Time
}

func (s *Service) clock() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now()
}

func (s *Service) settingsKey(c config.Config) string {
	k := ""
	for _, r := range c.Roots {
		k += r.Path + "\x00"
	}
	return k + string(rune('0'+c.Settings.ScanDepth))
}

// Repos is the list of repository folders, rediscovered when the roots or the depth
// change, when it is older than listTTL, or when force is set.
func (s *Service) Repos(ctx context.Context, force bool) ([]Found, error) {
	c := s.Store.Get()
	s.mu.Lock()
	defer s.mu.Unlock()
	key := s.settingsKey(c)
	if !force && s.found != nil && s.key == key && s.clock().Sub(s.at) < listTTL {
		return s.found, nil
	}
	depth := c.Settings.ScanDepth
	if depth <= 0 {
		depth = config.DefaultScanDepth
	}
	found, err := Discover(ctx, c.Roots, depth)
	if err != nil {
		return nil, err
	}
	if found == nil {
		found = []Found{}
	}
	s.found, s.key, s.at = found, key, s.clock()
	return found, nil
}

// Find returns one repository of the list by id.
func (s *Service) Find(ctx context.Context, id string) (Found, bool, error) {
	list, err := s.Repos(ctx, false)
	if err != nil {
		return Found{}, false, err
	}
	for _, f := range list {
		if f.ID == id {
			return f, true, nil
		}
	}
	return Found{}, false, nil
}

// BaseWant is how the base branch of a repository is chosen: the mode from Settings
// and the repository's own choice, if any.
func (s *Service) BaseWant(id string) string {
	set := s.Store.Get().Settings
	mode := set.GitBase
	if mode == "" {
		mode = BaseDefault
	}
	if o := set.GitBaseOverrides[id]; o != "" {
		return mode + "\x00" + o
	}
	return mode
}

// Overview reads every repository, parallel at most at a time, in list order.
func (s *Service) Overview(ctx context.Context, force bool) ([]Overview, error) {
	list, err := s.Repos(ctx, force)
	if err != nil {
		return nil, err
	}
	out := make([]Overview, len(list))
	sem := make(chan struct{}, parallel)
	var wg sync.WaitGroup
	for i, f := range list {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			out[i] = s.Git.overview(ctx, f, s.BaseWant(f.ID))
			out[i].FetchError = s.FetchError(f.ID)
		}()
	}
	wg.Wait()
	return out, ctx.Err()
}

// One reads a single repository's overview row.
func (s *Service) One(ctx context.Context, f Found) Overview {
	o := s.Git.overview(ctx, f, s.BaseWant(f.ID))
	o.FetchError = s.FetchError(f.ID)
	return o
}

// Changes returns the working-tree changes of a repository.
func (s *Service) Changes(ctx context.Context, f Found) (Changes, error) {
	if !owned(f.Dir) {
		return Changes{}, ErrNotOwned
	}
	extra, err := s.Git.filterOverrides(ctx, f.Dir)
	if err != nil {
		return Changes{}, err
	}
	out, err := s.Git.read(ctx, f.Dir, extra, []string{"status", "--porcelain=v2", "-z", "--untracked-files=all", "--ignore-submodules=dirty"})
	if err != nil {
		return Changes{}, err
	}
	return parseStatus(out).Changes, nil
}

// Dir returns the folder of a repository that may be read: owned by this user.
func (s *Service) Dir(f Found) (string, error) {
	if !owned(f.Dir) {
		return "", ErrNotOwned
	}
	return f.Dir, nil
}
