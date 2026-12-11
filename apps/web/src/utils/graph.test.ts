import { describe, expect, it } from "vitest";

import { addCommits, edgePath, edgesIn, newGraph, openEdges } from "./graph";

const c = (hash: string, ...parents: string[]) => ({ hash, parents });

describe("graph layout", () => {
    it("a straight line stays in lane 0", () => {
        const st = newGraph();
        addCommits(st, [c("c", "b"), c("b", "a"), c("a")]);
        expect(st.graph.nodes.map((n) => n.lane)).toEqual([0, 0, 0]);
        expect(st.graph.edges).toHaveLength(2);
        expect(st.graph.width).toBe(1);
        expect(new Set(st.graph.nodes.map((n) => n.color)).size).toBe(1);
    });

    it("a merge opens a second lane that rejoins at the fork", () => {
        // M merges S into main; S and A2 both come from A1
        //  M
        //  |\
        //  A2 S
        //  |/
        //  A1
        const st = newGraph();
        addCommits(st, [
            c("M", "A2", "S"),
            c("A2", "A1"),
            c("S", "A1"),
            c("A1"),
        ]);
        const lanes = st.graph.nodes.map((n) => n.lane);
        expect(lanes).toEqual([0, 0, 1, 0]);
        expect(st.graph.nodes[0]!.merge).toBe(true);
        expect(st.graph.width).toBe(2);
        // S → A1 runs down lane 1 and bends into lane 0
        const sEdge = st.graph.edges.find((e) => e.fromRow === 2)!;
        expect([sEdge.fromLane, sEdge.via, sEdge.toLane, sEdge.toRow]).toEqual([
            1, 1, 0, 3,
        ]);
        // the side lane has its own colour
        expect(st.graph.nodes[2]!.color).not.toBe(st.graph.nodes[1]!.color);
        expect(openEdges(st)).toEqual([]);
    });

    it("two branch tips side by side, and a freed lane is reused", () => {
        const st = newGraph();
        addCommits(st, [
            c("x2", "x1"),
            c("y1", "base"),
            c("x1", "base"),
            c("base"),
            c("z", "w"),
        ]);
        expect(st.graph.nodes.map((n) => n.lane)).toEqual([0, 1, 0, 0, 0]);
    });

    it("continues across pages and reports open lines", () => {
        const st = newGraph();
        addCommits(st, [c("M", "A2", "S"), c("A2", "A1")]);
        const open = openEdges(st);
        expect(open.map((e) => [e.fromRow, e.via, e.toRow])).toEqual([
            [0, 1, 2], // M → S, waiting in lane 1
            [1, 0, 2], // A2 → A1
        ]);
        addCommits(st, [c("S", "A1"), c("A1")]);
        expect(st.graph.nodes.map((n) => n.lane)).toEqual([0, 0, 1, 0]);
        expect(openEdges(st)).toEqual([]);
    });

    it("an octopus merge takes one lane per parent", () => {
        const st = newGraph();
        addCommits(st, [c("O", "a", "b", "d"), c("a"), c("b"), c("d")]);
        expect(st.graph.nodes.map((n) => n.lane)).toEqual([0, 0, 1, 2]);
        expect(st.graph.width).toBe(3);
    });
});

describe("edge paths", () => {
    it("a straight edge is one vertical line", () => {
        expect(
            edgePath(
                {
                    fromRow: 0,
                    fromLane: 0,
                    via: 0,
                    toRow: 2,
                    toLane: 0,
                    color: 0,
                },
                30,
                14,
            ),
        ).toBe("M7 15V75");
    });
    it("a lane change bends", () => {
        const d = edgePath(
            { fromRow: 2, fromLane: 1, via: 1, toRow: 3, toLane: 0, color: 1 },
            30,
            14,
        );
        expect(d.startsWith("M21 75C")).toBe(true);
        expect(d.endsWith("7 105")).toBe(true);
    });
    it("only edges on screen are drawn", () => {
        const e = [
            { fromRow: 0, fromLane: 0, via: 0, toRow: 1, toLane: 0, color: 0 },
            { fromRow: 0, fromLane: 1, via: 1, toRow: 50, toLane: 0, color: 1 },
            {
                fromRow: 60,
                fromLane: 0,
                via: 0,
                toRow: 61,
                toLane: 0,
                color: 0,
            },
        ];
        expect(edgesIn(e, 20, 40)).toEqual([e[1]]);
    });
});
