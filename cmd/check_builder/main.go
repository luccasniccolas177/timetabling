package main

import (
	"fmt"
	"log"
	"path/filepath"
	"strings"
	"timetabling/internal/data"
	"timetabling/internal/models"
	"timetabling/internal/solver"
)

func main() {
	coursesPath := filepath.Join("data", "udp_data_final.json")
	teachersPath := filepath.Join("data", "udp_teachers_db.json")
	roomsPath := filepath.Join("data", "rooms.csv")
	constraintsPath := filepath.Join("data", "rooms_constraints.json")

	fmt.Println("1. Loading Data...")
	d, err := data.LoadData(coursesPath, teachersPath, roomsPath, constraintsPath)
	if err != nil {
		log.Fatalf("Error loading data: %v", err)
	}
	fmt.Printf("Loaded %d sections\n", len(d.Sections))
	fmt.Printf("Loaded %d rooms\n", len(d.Rooms))

	fmt.Println("2. Building Graph...")
	nodes, err := solver.BuildGraph(d)
	if err != nil {
		log.Fatalf("Error building graph: %v", err)
	}

	fmt.Printf("Generated %d EventInstance nodes\n", len(nodes))

	// Analysis
	byType := make(map[models.EventType]int)
	for _, n := range nodes {
		byType[n.Type]++
	}
	fmt.Printf("Nodes by Type: %+v\n", byType)

	// Verification 1: CBF1000 Catedra 6 (Merging Check)
	var mecID int
	for _, c := range d.Courses {
		if c.Code == "CBF1000" {
			mecID = c.ID
			break
		}
	}

	fmt.Println("\n[Verification 1] CBF1000 (Mecánica) Catedra 6 (Merge Check)")
	foundCBF := false
	for _, n := range nodes {
		if n.CourseID == mecID && n.Type == models.CAT && n.EventNumber == 6 {
			foundCBF = true
			fmt.Printf("  ID: %d\n", n.ID)
			fmt.Printf("  Size: %d\n", n.EventSize)
			fmt.Printf("  Parent Sections: %v\n", n.ParentSectionIDs)
			fmt.Printf("  TeacherIDs: %v\n", n.TeacherIDs)
			break
		}
	}
	if !foundCBF {
		fmt.Println("Error: CBF1000 Catedra 6 not found in nodes!")
	}

	// Verification 2: CIT1000 Programación (Lab Constraints Check)
	fmt.Println("\n[Verification 2] CIT1000 (Programación) Lab Constraints")
	var progID int
	for _, c := range d.Courses {
		if c.Code == "CIT1000" {
			progID = c.ID
			break
		}
	}

	foundProg := false
	for _, n := range nodes {
		// Programación lectures (CAT) should be in Lab
		if n.CourseID == progID && (n.Type == models.CAT || n.Type == models.AY) {
			foundProg = true
			fmt.Printf("  Event %d Type %s Constraints: %v\n", n.EventNumber, n.Type, n.RoomConstraints)
			// verify if constraint includes LAB D
			hasLabD := false
			for _, rc := range n.RoomConstraints {
				if strings.Contains(rc, "LAB") {
					hasLabD = true // Simplistic check that it asks for a LAB
				}
			}
			if !hasLabD {
				fmt.Println("  [FAIL] Expected Lab constraint for Programación!")
			}
			break // Just show one example
		}
	}
	if !foundProg {
		fmt.Println("Error: CIT1000 Lab events not found!")
	}

	// Verification 3: Room Tags
	fmt.Println("\n[Verification 3] Room Tags Loading")
	labCount := 0
	for _, r := range d.Rooms {
		for _, tag := range r.Tags {
			if tag == "LAB" {
				labCount++
			}
		}
	}
	fmt.Printf("  Rooms tagged as LAB: %d\n", labCount)
}
