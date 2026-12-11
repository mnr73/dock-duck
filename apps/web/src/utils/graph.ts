/**
 * Lays out a commit graph the way Git Graph and GitKraken draw it: every commit
 * gets a column (lane) and edges run from a commit down to its parents. Input is the
 * log in topological order (children before parents), page by page: the layout is
 * incremental, so loading the next page continues the same lanes.
 */

export interface GraphCommit {
    hash: string;
    parents: string[];
}

/**
 * A line from a child (fromRow, fromLane) to a parent (toRow, toLane). It runs
 * down lane `via`, which was kept free for it, bending out of the child's lane
 * and into the parent's where they differ.
 */
export interface Edge {
    fromRow: number;
    fromLane: number;
    via: number;
    toRow: number;
    toLane: number;
    /** colour index (a lane keeps its colour while it lives) */
    color: number;
    /** the parent is not loaded yet: the line runs off the bottom */
    open?: boolean;
}

export interface Node {
    lane: number;
    color: number;
    /** a merge commit (two or more parents) */
    merge: boolean;
}

export interface Graph {
    nodes: Node[];
    edges: Edge[];
    /** widest lane count seen, for the column width */
    width: number;
}

type Pending = Omit<Edge, "toRow" | "toLane">;

/** State kept between pages. */
export interface GraphState {
    /** the commit each lane is waiting for (null = free) */
    lanes: (string | null)[];
    laneColor: number[];
    pending: Map<string, Pending[]>;
    nextColor: number;
    graph: Graph;
}

export const COLORS = 8;

export function newGraph(): GraphState {
    return {
        lanes: [],
        laneColor: [],
        pending: new Map(),
        nextColor: 0,
        graph: { nodes: [], edges: [], width: 0 },
    };
}

function take(st: GraphState, want: string, color: number): number {
    let i = st.lanes.indexOf(null);
    if (i < 0) i = st.lanes.length;
    st.lanes[i] = want;
    st.laneColor[i] = color;
    return i;
}

/** Adds the next page of commits to the layout. */
export function addCommits(st: GraphState, commits: GraphCommit[]): void {
    const { lanes, graph } = st;
    for (const c of commits) {
        const row = graph.nodes.length;
        const waiting: number[] = [];
        lanes.forEach((w, i) => w === c.hash && waiting.push(i));
        const free = lanes.indexOf(null);
        const lane = waiting[0] ?? (free < 0 ? lanes.length : free);
        const color = waiting.length
            ? st.laneColor[lane]!
            : st.nextColor++ % COLORS;
        for (const i of waiting) lanes[i] = null;
        for (const p of st.pending.get(c.hash) ?? [])
            graph.edges.push({ ...p, toRow: row, toLane: lane });
        st.pending.delete(c.hash);
        graph.nodes.push({ lane, color, merge: c.parents.length > 1 });

        c.parents.forEach((p, k) => {
            let via: number;
            let edgeColor: number;
            if (k === 0) {
                // the first parent continues this lane, even when another lane already
                // waits for it: both run down and meet at the parent (as Git Graph draws)
                lanes[lane] = p;
                st.laneColor[lane] = color;
                via = lane;
                edgeColor = color;
            } else if ((via = lanes.indexOf(p)) >= 0) {
                // a merge from a branch that already has a lane: join it
                edgeColor = st.laneColor[via]!;
            } else {
                edgeColor = st.nextColor++ % COLORS;
                via = take(st, p, edgeColor);
            }
            const list = st.pending.get(p) ?? [];
            list.push({ fromRow: row, fromLane: lane, via, color: edgeColor });
            st.pending.set(p, list);
        });
        while (lanes.length && lanes.at(-1) === null) {
            lanes.pop();
            st.laneColor.pop();
        }
        graph.width = Math.max(graph.width, lanes.length, lane + 1);
    }
}

/** Lines still waiting for a parent below the loaded rows (drawn to the bottom). */
export function openEdges(st: GraphState): Edge[] {
    const rows = st.graph.nodes.length;
    const out: Edge[] = [];
    for (const list of st.pending.values())
        for (const p of list)
            out.push({ ...p, toRow: rows, toLane: p.via, open: true });
    return out;
}

/** SVG path of an edge for rows of `rowH` px and lanes of `laneW` px. */
export function edgePath(
    e: Edge,
    rowH: number,
    laneW: number,
    padX = laneW / 2,
): string {
    const x = (l: number) => padX + l * laneW;
    const y1 = e.fromRow * rowH + rowH / 2;
    const y2 = e.toRow * rowH + rowH / 2;
    const [xa, xv, xb] = [x(e.fromLane), x(e.via), x(e.toLane)];
    const curve = (fx: number, fy: number, tx: number, ty: number) =>
        `C${fx} ${fy + (ty - fy) * 0.55} ${tx} ${ty - (ty - fy) * 0.55} ${tx} ${ty}`;
    let d = `M${xa} ${y1}`;
    let y = y1;
    if (xv !== xa) {
        // bend out of the child's lane within one row
        const yb = Math.min(y1 + rowH, y2);
        d += curve(xa, y1, xv, yb);
        y = yb;
    }
    if (xb !== xv) {
        const yb = Math.max(y2 - rowH, y);
        if (yb > y) d += `V${yb}`;
        d += curve(xv, yb, xb, y2);
    } else if (y2 > y) {
        d += `V${y2}`;
    }
    return d;
}

/** Edges that cross the rows first..last (draw only what is on screen). */
export function edgesIn(edges: Edge[], first: number, last: number): Edge[] {
    return edges.filter((e) => e.toRow >= first && e.fromRow <= last);
}
