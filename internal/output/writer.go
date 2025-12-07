package output

import (
	"encoding/json"
	"os"
	"timetabling/internal/models"
)

// ScheduledEvent represents an item in the assigned list
type ScheduledEvent struct {
	EventID    int      `json:"event_id"`
	CourseCode string   `json:"course_code"`
	CourseName string   `json:"course_name"`
	EventType  string   `json:"event_type"`
	Section    string   `json:"section"` // e.g. "Section 1"
	RoomName   string   `json:"room_name"`
	IsLab      bool     `json:"is_lab"`
	Teachers   []string `json:"teachers"`
	Enrolled   int      `json:"enrolled_size"`
}

// UnassignedEvent represents a failure
type UnassignedEvent struct {
	EventID    int    `json:"event_id"`
	CourseCode string `json:"course_code"`
	CourseName string `json:"course_name"`
	EventType  string `json:"event_type"`
	Size       int    `json:"enrolled_size"`
	Reason     string `json:"reason"` // "No TimeSlot" or "No Room"
}

// WriteJSONReports generates the two requested JSON files
func WriteJSONReports(
	events []models.EventInstance,
	schedule map[int]int, // EventID -> TimeSlot
	roomsAssigned map[int]models.Room, // EventID -> Room
	courses []models.Course,
	teachers []models.Teacher,
	fileAssigned string,
	fileUnassigned string,
) error {

	// Prepare fast lookups
	courseMap := make(map[int]models.Course)
	for _, c := range courses {
		courseMap[c.ID] = c
	}
	teacherMap := make(map[int]string)
	for _, t := range teachers {
		teacherMap[t.ID] = t.Name
	}

	// Buckets for 35 blocks
	blocks := make(map[int][]ScheduledEvent)
	var unassigned []UnassignedEvent

	for _, e := range events {
		c := courseMap[e.CourseID]

		// Teachers names
		var tNames []string
		for _, tid := range e.TeacherIDs {
			if name, ok := teacherMap[tid]; ok {
				tNames = append(tNames, name)
			}
		}

		slot, hasSlot := schedule[e.ID]
		// Determine Status
		if !hasSlot || slot == 0 {
			// Failed at DSATUR level (Time)
			unassigned = append(unassigned, UnassignedEvent{
				EventID:    e.ID,
				CourseCode: c.Code,
				CourseName: c.Name,
				EventType:  string(e.Type),
				Size:       e.EventSize,
				Reason:     "No Time Slot Available (Graph Conflict)",
			})
			continue
		}

		room, hasRoom := roomsAssigned[e.ID]
		if !hasRoom {
			// Failed at Room Assignment level
			unassigned = append(unassigned, UnassignedEvent{
				EventID:    e.ID,
				CourseCode: c.Code,
				CourseName: c.Name,
				EventType:  string(e.Type),
				Size:       e.EventSize,
				Reason:     "No Room Available (Capacity/Constraint)",
			})
			continue
		}

		// Check for LAB tag
		isLab := false
		for _, tag := range room.Tags {
			if tag == "LAB" {
				isLab = true
				break
			}
		}

		// Assigned!
		sev := ScheduledEvent{
			EventID:    e.ID,
			CourseCode: c.Code,
			CourseName: c.Name,
			EventType:  string(e.Type),
			Section:    "Section ?", // We merged sections, so this might represent multiple. Use ParentSectionIDs?
			RoomName:   room.Name,
			IsLab:      isLab, // Updated
			Teachers:   tNames,
			Enrolled:   e.EventSize,
		}
		// Note: Section Number is not easily available in EventInstance (we dropped it during merge, only stored ParentSectionIDs).
		// For display, we can leave it generic or try to fetch from somewhere if crucial.
		// Let's rely on Course Code + Type.

		blocks[slot] = append(blocks[slot], sev)
	}

	// 1. Write Assigned JSON
	// Structure: map[string][]ScheduledEvent where key is "Block X"
	finalSchedule := make(map[string][]ScheduledEvent)
	for i := 1; i <= 35; i++ {
		key := "Block_" + itos(i)
		finalSchedule[key] = blocks[i]
	}

	f1, err := os.Create(fileAssigned)
	if err != nil {
		return err
	}
	defer f1.Close()

	enc1 := json.NewEncoder(f1)
	enc1.SetIndent("", "  ")
	if err := enc1.Encode(finalSchedule); err != nil {
		return err
	}

	// 2. Write Unassigned JSON
	f2, err := os.Create(fileUnassigned)
	if err != nil {
		return err
	}
	defer f2.Close()

	enc2 := json.NewEncoder(f2)
	enc2.SetIndent("", "  ")
	if err := enc2.Encode(unassigned); err != nil {
		return err
	}

	return nil
}

func itos(i int) string {
	// Simple int to string
	bytes := []byte{}
	if i == 0 {
		return "0"
	}
	for i > 0 {
		digit := i % 10
		bytes = append([]byte{byte('0' + digit)}, bytes...)
		i /= 10
	}
	return string(bytes)
}
