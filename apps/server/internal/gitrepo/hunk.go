package gitrepo

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
)

// A patch as git prints it for one file: header lines, then hunks that each start
// with "@@ -a,b +c,d @@".

// ErrStale means the file changed since the client read its diff: the hunk it
// names may no longer be the same, so nothing is applied.
var ErrStale = errors.New("the file changed since its diff was read; reload it")

// ErrNoHunk is a hunk index that the diff does not have.
var ErrNoHunk = errors.New("no such hunk")

// Digest identifies the exact text of a diff. The client sends back the digest of
// the diff it saw with a hunk action; the server recomputes the diff and refuses if
// they differ.
func Digest(patch string) string {
	sum := sha256.Sum256([]byte(patch))
	return hex.EncodeToString(sum[:16])
}

// splitPatch returns the header (everything before the first hunk) and the hunks.
func splitPatch(patch string) (header string, hunks []string) {
	lines := strings.SplitAfter(patch, "\n")
	var h strings.Builder
	var cur *strings.Builder
	for _, l := range lines {
		if l == "" {
			continue
		}
		if strings.HasPrefix(l, "@@ ") {
			if cur != nil {
				hunks = append(hunks, cur.String())
			}
			cur = &strings.Builder{}
		}
		if cur == nil {
			h.WriteString(l)
		} else {
			cur.WriteString(l)
		}
	}
	if cur != nil {
		hunks = append(hunks, cur.String())
	}
	return h.String(), hunks
}

// hunkPatch is the patch that holds only hunk n of patch, ready for `git apply`.
// Binary diffs and diffs of new, deleted or renamed files are refused: those are
// staged or discarded as a whole file.
func hunkPatch(patch string, n int) (string, error) {
	header, hunks := splitPatch(patch)
	if n < 0 || n >= len(hunks) {
		return "", ErrNoHunk
	}
	if !strings.HasPrefix(header, "diff --git ") {
		return "", ErrNoHunk
	}
	for _, l := range strings.Split(header, "\n") {
		for _, p := range []string{"Binary files ", "GIT binary patch", "rename from ", "copy from ", "new file mode ", "deleted file mode "} {
			if strings.HasPrefix(l, p) {
				return "", ErrWholeFile
			}
		}
	}
	out := header + hunks[n]
	if !strings.HasSuffix(out, "\n") {
		out += "\n"
	}
	return out, nil
}

// ErrWholeFile is a hunk action on a file that can only be handled as a whole.
var ErrWholeFile = errors.New("this file can only be staged or discarded as a whole")
