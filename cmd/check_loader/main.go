package main

import (
	"fmt"
	"log"
	"path/filepath"
	"timetabling/internal/data"
)

func main() {
	// Paths relative to project root assuming running from root
	coursesPath := filepath.Join("data", "udp_data_final.json")
	teachersPath := filepath.Join("data", "udp_teachers_db.json")
	roomsPath := filepath.Join("data", "rooms.csv")

	fmt.Println("Loading data from data/udp_data_final.json, data/udp_teachers_db.json and data/rooms.csv...")

	d, err := data.LoadData(coursesPath, teachersPath, roomsPath)
	if err != nil {
		log.Fatalf("Error loading data: %v", err)
	}

	fmt.Printf("Successfully loaded %d base courses\n", len(d.Courses))
	fmt.Printf("Loaded %d sections\n", len(d.Sections))
	fmt.Printf("Loaded %d teachers\n", len(d.Teachers))

	// Verification: Check CBF1000 section 11
	// Logic: Look for Course CBF1000, then see if we have sections for it.

	// Find ID of CBF1000
	var mecID int
	for _, c := range d.Courses {
		if c.Code == "CBF1000" {
			mecID = c.ID
			break
		}
	}

	if mecID == 0 {
		log.Fatalf("Could not find CBF1000 in base courses")
	}

	// Count sections for mecID
	count := 0
	var sampleSec interface{}
	for _, s := range d.Sections {
		if s.CourseID == mecID {
			count++
			if s.SectionNumber == 11 {
				sampleSec = s
			}
		}
	}
	fmt.Printf("Found %d sections for CBF1000\n", count)

	if sampleSec != nil {
		fmt.Printf("Sample Section 11 found: %+v\n", sampleSec)
	} else {
		fmt.Printf("Warning: Section 11 for CBF1000 not found\n")
	}
}
