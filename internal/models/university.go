package models

import (
	"encoding/json"
	"fmt"
)

type Major string
type EventType string

const (
	EIT Major = "CIVIL_INFORMATICA_TELECOMUNICACIONES"
	EOC Major = "CIVIL_OBRAS_CIVILES"
	IND Major = "CIVIL_INDUSTRIAL"

	CAT EventType = "CATEDRA"
	AY  EventType = "AYUDANTIA"
	LAB EventType = "LABORATORIO"
)

type Requirement struct {
	Major    Major
	Semester int
}

type Distribution struct {
	NumLectures        int
	NumAssistants      int
	NumLabs            int
	DurationLectures   int
	DurationAssistants int
	DurationLabs       int
}

type Course struct {
	ID           int
	Name         string
	Code         string
	Requirements []Requirement
	Distribution Distribution
}

type TeacherList []string

func (tl *TeacherList) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		*tl = nil
		return nil
	}
	// Try array
	var arr []string
	if err := json.Unmarshal(data, &arr); err == nil {
		*tl = TeacherList(arr)
		return nil
	}
	// Try string
	var str string
	if err := json.Unmarshal(data, &str); err == nil {
		*tl = TeacherList{str}
		return nil
	}
	return fmt.Errorf("invalid inputs for TeacherList: %s", data)
}

// EventInfo: Detalles del evento dentro de una sección (del JSON)
type EventInfo struct {
	EventNumber int         `json:"event_number"`
	Teacher     TeacherList `json:"teacher"` // Nombre del profe (puede ser null/vacío en JSON)
}

type Section struct {
	ID             int
	CourseID       int
	SectionNumber  int                       `json:"section_number"`
	StudentsNumber int                       `json:"total_enrolled"`
	AssignedEvents map[EventType][]EventInfo `json:"assigned_events"`
}

// EventLogical: Agrupador abstracto (opcional, pero útil para la DB)
type EventLogical struct {
	ID               int
	CourseID         int
	ParentSectionIDs []int
	Type             EventType
	RequiresLab      bool
	Frequency        int
}

// EventInstance: El Nodo Real del Grafo
type EventInstance struct {
	ID               int
	LogicalEventID   int
	CourseID         int
	ParentSectionIDs []int
	Type             EventType
	DurationBlocks   int
	TeacherIDs       []int // Changed from *int to []int for multiple teachers
	EventSize        int
	RequiresLab      bool     // Deprecated? Kept for fast check.
	RoomConstraints  []string // List of valid Room.Codes or specific types e.g. "LAB D"

	// --- CAMPOS NUEVOS ---

	// EventNumber: El número extraído del Excel (ej: 6 para "Cátedra 06").
	// Vital para depurar y saber qué evento físico es.
	EventNumber int

	// FixedBlock: Si no es nil, el algoritmo NO debe mover este evento.
	// Debe forzarlo a este bloque específico (ej: Bloque 12).
	FixedBlock *int
}

type Room struct {
	ID   int
	Name string
	Code string // e.g. "LAB D", "302"

	// Tags/Capabilities: "CLASSROOM", "LAB", "PC", "DRAWING_TABLE"
	Tags []string

	Capacity int

	// UnavailableBlocks: Bloques donde la sala está ocupada por
	// mantenimiento o eventos externos a la facultad.
	// Key: ID del Bloque, Value: true si está ocupado.
	UnavailableBlocks map[int]bool // ← NUEVO
}

type Teacher struct {
	ID   int    `json:"id"`
	Name string `json:"name"`

	// UnavailableBlocks: Restricción dura. El profesor NO puede en estos bloques.
	// Key: ID del Bloque, Value: true si está ocupado.
	// Esto se carga desde tu JSON 'udp_teachers_db.json'.
	UnavailableBlocks map[int]bool `json:"unavailable_blocks"`
}
