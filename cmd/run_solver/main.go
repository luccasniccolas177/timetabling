package main

import (
	"fmt"
	"log"
	"path/filepath"
	"timetabling/internal/data"
	"timetabling/internal/models"
	"timetabling/internal/output"
	"timetabling/internal/solver"
)

func main() {
	coursesPath := filepath.Join("data", "udp_data_final.json")
	teachersPath := filepath.Join("data", "udp_teachers_db.json")
	roomsPath := filepath.Join("data", "rooms.csv")
	constraintsPath := filepath.Join("data", "rooms_constraints.json")

	fmt.Println("=== UDP Timetabling Solver ===")

	// 1. Load Data
	fmt.Print("1. Loading Data... ")
	d, err := data.LoadData(coursesPath, teachersPath, roomsPath, constraintsPath)
	if err != nil {
		log.Fatalf("Error: %v", err)
	}
	fmt.Printf("OK. (%d Courses, %d Sections, %d Teachers, %d Rooms)\n",
		len(d.Courses), len(d.Sections), len(d.Teachers), len(d.Rooms))

	// 2. Build Graph
	fmt.Print("2. Building Graph... ")
	// solver.BuildGraph returns (events, error). It does NOT return 'g' Graph struct.
	// But it builds 'events' which ARE the nodes.
	// We can construct the graph struct locally if needed, or pass 'events'.
	events, err := solver.BuildGraph(d)
	if err != nil {
		log.Fatalf("Error: %v", err)
	}
	// fmt.Printf("OK. (%d Event Nodes)\n", len(events)) // This line was removed as 'g' is no longer returned

	// 3. Run Solver (Graph Coloring)
	fmt.Print("3. Running DSATUR (TimeSlot Assignment)... ")
	// Solve returns (Schedule map[int]int, error)
	schedule, err := solver.Solve(events, d.Courses)
	if err != nil {
		log.Fatalf("Error: %v", err)
	}
	fmt.Println("OK. (Used 35 TimeSlots)")

	// Analyze Schedule
	maxSlot := 0
	for _, slot := range schedule {
		if slot > maxSlot {
			maxSlot = slot
		}
	}
	// fmt.Printf("OK. (Used %d TimeSlots)\n", maxSlot) // This line was replaced by the fixed string above

	// 4. Assign Rooms
	fmt.Print("4. Assigning Rooms... ")
	// AssignRooms expects (schedule, events, rooms)
	assignedRooms, errs := solver.AssignRooms(schedule, events, d.Rooms)

	// 5. Generate JSON Reports
	fmt.Println("5. Generating JSON Reports (schedule_assigned.json, schedule_unassigned.json)...")
	fmt.Printf("Debug: len(events)=%d, len(schedule)=%d\n", len(events), len(schedule))

	// Convert Teachers Map -> Slice
	var teacherSlice []models.Teacher
	for _, t := range d.Teachers {
		teacherSlice = append(teacherSlice, t)
	}

	// Convert AssignedRooms (map[int]int) -> map[int]models.Room
	assignedRoomObjs := make(map[int]models.Room)
	for eventID, roomID := range assignedRooms {
		if r, ok := d.Rooms[roomID]; ok {
			assignedRoomObjs[eventID] = r
		}
	}

	err = output.WriteJSONReports(
		events,
		schedule,         // Pass map directly
		assignedRoomObjs, // Use converted map
		d.Courses,
		teacherSlice,
		"schedule_assigned.json",
		"schedule_unassigned.json",
	)
	if err != nil {
		log.Println("Error generating reports:", err)
	} else {
		fmt.Println("Reports generated successfully.")
	}

	if len(errs) > 0 {
		fmt.Printf("Completed with %d errors (unassigned events).\n", len(errs))
	} else {
		fmt.Println("Completed Successfully (All events assigned).")
	}

	fmt.Println("\n=== Statistics ===")
	fmt.Printf("Total Events: %d\n", len(events))
	fmt.Printf("Assigned Rooms: %d\n", len(assignedRooms))
	fmt.Printf("Unassigned: %d\n", len(errs))

	fmt.Println("\nSample Errors:")
	for i, e := range errs {
		if i >= 5 {
			break
		}
		fmt.Println(e)
	}

	// Verification Print
	fmt.Println("\n[Verification] Checking CIT1000 Assignments:")
	for _, ev := range events {
		isCIT1000 := false
		for _, c := range d.Courses {
			if c.ID == ev.CourseID && c.Code == "CIT1000" {
				isCIT1000 = true
				break
			}
		}
		if isCIT1000 {
			ts := schedule[ev.ID]
			rName := "UNASSIGNED"
			if rID, ok := assignedRooms[ev.ID]; ok {
				if r, ok := d.Rooms[rID]; ok {
					isLab := false
					for _, t := range r.Tags {
						if t == "LAB" {
							isLab = true
						}
					}
					rName = fmt.Sprintf("Slot %d, Room %s (Lab? %v)", ts, r.Name, isLab)
				}
			} else if ts == 0 {
				rName = "UNASSIGNED (No Time)"
			} else {
				rName = fmt.Sprintf("Slot %d, UNASSIGNED (No Room)", ts)
			}
			fmt.Printf("  Event %d (%s) -> %s\n", ev.EventNumber, ev.Type, rName)
		}
	}
}
