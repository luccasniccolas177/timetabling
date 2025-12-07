package main

import (
	"fmt"
	"log"
	"path/filepath"
	"sort"
	"timetabling/internal/data"
	"timetabling/internal/models"
	"timetabling/internal/solver"
)

func main() {
	fmt.Println("=== DEBUG: Conflict Analysis ===")

	// Load Data
	coursesPath := filepath.Join("data", "udp_data_final.json")
	teachersPath := filepath.Join("data", "udp_teachers_db.json")
	roomsPath := filepath.Join("data", "rooms.csv")
	constraintsPath := filepath.Join("data", "rooms_constraints.json")

	d, err := data.LoadData(coursesPath, teachersPath, roomsPath, constraintsPath)
	if err != nil {
		log.Fatal(err)
	}

	// Build Graph
	events, err := solver.BuildGraph(d)
	if err != nil {
		log.Fatal(err)
	}

	// Build Adjacency manually to analyze neighbors
	// (We can't access solver internal adj easily without exporting, or we just copy logic)
	// Let's modify solver to export "BuildAdjacency" or just act as the solver would.
	// Actually, we can use `solver.Solve` but we want to inspect the failure state.
	// Modification: Add a Debug function to solver package? Or just inline the conflict logic here?
	// Inlining check logic is safer to avoid polluting solver package too much,
	// but reusing solver logic guarantees consistency.
	// Let's rely on `solver.Solve` returning the colored list (with zeros).

	// Better: Run Solve, get the colors. For every event with Color 0, analyze WHY.
	// To do "Why", we need the graph.
	// Let's expose `BuildAdjacency` in `solver/solver.go` (uppercase) or just create a helper here.

	// Build Map for AreConflicting
	courseMap := make(map[int]models.Course)
	for _, c := range d.Courses {
		courseMap[c.ID] = c
	}

	n := len(events)
	adj := make([][]int, n)
	// Quadratic check (O(N^2)) - fine for 741 events for debugging
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			if solver.AreConflicting(&events[i], &events[j], courseMap) {
				adj[i] = append(adj[i], j)
				adj[j] = append(adj[j], i)
			}
		}
	}

	fmt.Printf("Graph Built. Nodes: %d. Edges: %d (calculated locally)\n", n, countEdges(adj))

	// Run Solver
	schedule, err := solver.Solve(events, d.Courses)
	if err != nil {
		log.Fatal(err)
	}

	// Convert Map back to Slice matched to events order
	colors := make([]int, n)
	for i, e := range events {
		if c, ok := schedule[e.ID]; ok {
			colors[i] = c
		} else {
			// Should be in map even if 0? Or maybe omitted.
			// Assume 0 if missing.
			colors[i] = 0
		}
	}

	unassignedCount := 0
	type FailureAnalysis struct {
		Event            models.EventInstance
		Degree           int
		BlockedColors    int
		TeacherConflicts int
		StudentConflicts int
	}
	var failures []FailureAnalysis

	for i, c := range colors {
		if c == 0 {
			unassignedCount++

			// Analyze Neighbors
			blocked := make(map[int]bool)
			teacherConfl := 0
			studentConfl := 0

			for _, neighborIdx := range adj[i] {
				neighborColor := colors[neighborIdx]
				if neighborColor != 0 {
					blocked[neighborColor] = true
				}

				// Why conflict?
				if hasTeacherConflict(&events[i], &events[neighborIdx]) {
					teacherConfl++
				} else {
					// Assumed student conflict
					studentConfl++
				}
			}

			failures = append(failures, FailureAnalysis{
				Event:            events[i],
				Degree:           len(adj[i]),
				BlockedColors:    len(blocked),
				TeacherConflicts: teacherConfl,
				StudentConflicts: studentConfl,
			})
		}
	}

	fmt.Printf("\nTotal Unassigned (Time Slot Failure): %d\n", unassignedCount)

	// Sort by Degree (Most constrained)
	sort.Slice(failures, func(i, j int) bool {
		return failures[i].Degree > failures[j].Degree
	})

	fmt.Println("\n=== TOP 20 FAILED EVENTS (Most Conflicted) ===")
	for i := 0; i < 20 && i < len(failures); i++ {
		f := failures[i]
		cName := "Unknown"
		for _, c := range d.Courses {
			if c.ID == f.Event.CourseID {
				cName = c.Name
				break
			}
		}

		fmt.Printf("#%d Course: %s | Type: %s | Size: %d\n", i+1, cName, f.Event.Type, f.Event.EventSize)
		fmt.Printf("   Degree: %d | Unique Neighbors' Colors: %d/35\n", f.Degree, f.BlockedColors)
		fmt.Printf("   Conflicts -> Teachers: %d | Students: %d\n", f.TeacherConflicts, f.StudentConflicts)
		if f.BlockedColors >= 35 {
			fmt.Println("   STATUS: FULLY BLOCKED (No slots available)")
		} else {
			fmt.Println("   STATUS: Failed due to Heuristic/Ordering or Soft Constraints?")
		}
		fmt.Println("------------------------------------------------")
	}
}

func countEdges(adj [][]int) int {
	c := 0
	for _, a := range adj {
		c += len(a)
	}
	return c / 2
}

func hasTeacherConflict(e1, e2 *models.EventInstance) bool {
	for _, t1 := range e1.TeacherIDs {
		for _, t2 := range e2.TeacherIDs {
			if t1 == t2 {
				return true
			}
		}
	}
	return false
}
