package solver

import (
	"strings"
	"timetabling/internal/data"
	"timetabling/internal/models"
)

// BuildGraph transforma las secciones administrativas en nodos físicos (EventInstances)
// Fusionando aquellas que comparten el mismo número de evento.
func BuildGraph(d *data.Data) ([]models.EventInstance, error) {
	// Key para identificar eventos únicos
	type nodeKey struct {
		CourseID    int
		Type        models.EventType
		EventNumber int
	}

	// Mapa temporal para agrupar
	// Usamos puntero para ir actualizando el nodo in-place
	groupedEvents := make(map[nodeKey]*models.EventInstance)

	// Mapa auxiliar para rastrear nombres de profes por evento
	eventTeachers := make(map[nodeKey][]string)

	for _, sec := range d.Sections {
		for eType, events := range sec.AssignedEvents {
			for _, evInfo := range events {
				key := nodeKey{
					CourseID:    sec.CourseID,
					Type:        eType,
					EventNumber: evInfo.EventNumber,
				}

				// 1. Recuperar o Inicializar Nodo
				if node, exists := groupedEvents[key]; exists {
					// FUSIONAR
					node.ParentSectionIDs = append(node.ParentSectionIDs, sec.ID)
					// Sumamos estudiantes (capacidad requerida total)
					node.EventSize += sec.StudentsNumber
				} else {
					// CREAR NUEVO
					newNode := &models.EventInstance{
						CourseID:         sec.CourseID,
						ParentSectionIDs: []int{sec.ID},
						Type:             eType,
						EventNumber:      evInfo.EventNumber,
						EventSize:        sec.StudentsNumber,
						RequiresLab:      (eType == models.LAB), // Regla simple por ahora
						// DurationBlocks: Se debe buscar en Course.Distribution
						// Lo haremos en una segunda pasada o lookup directo aquí
					}
					groupedEvents[key] = newNode
				}

				// 2. Acumular Profesores (para luego resolver ID único o múltiple)
				if evInfo.Teacher != nil {
					// evInfo.Teacher es []string
					currentList := eventTeachers[key]
					// Agregar solo si no existe ya en la lista (evitar duplicados de merge)
					for _, tName := range evInfo.Teacher {
						found := false
						for _, existing := range currentList {
							if existing == tName {
								found = true
								break
							}
						}
						if !found {
							eventTeachers[key] = append(eventTeachers[key], tName)
						}
					}
				}
			}
		}
	}

	// Convertir mapa a slice y resolver campos faltantes
	var result []models.EventInstance

	// Pre-lookup courses para eficiencia (ID -> Course)
	courseMap := make(map[int]models.Course)
	for _, c := range d.Courses {
		courseMap[c.ID] = c
	}

	idCounter := 1
	for key, node := range groupedEvents {
		node.ID = idCounter
		idCounter++

		// Resolver TeacherIDs
		teachersList := eventTeachers[key]
		for _, tRef := range teachersList {
			tName := strings.ToLower(tRef)
			var foundID int
			for _, t := range d.Teachers {
				if strings.ToLower(t.Name) == tName {
					foundID = t.ID
					break
				}
			}
			if foundID != 0 {
				node.TeacherIDs = append(node.TeacherIDs, foundID)
			}
		}

		// Constraints de Sala (Desde archivo externo)
		if course, ok := courseMap[key.CourseID]; ok {
			// 1. Buscar constraint específico para el curso
			if courseConstraints, ok := d.Constraints[course.Code]; ok {
				// Buscar por Tipo de Evento (EJ: "LABORATORIO", "CATEDRA")
				// key.Type es models.EventType (string "LABORATORIO" etc)
				eTypeStr := string(key.Type)
				if constraints, ok := courseConstraints[eTypeStr]; ok {
					node.RoomConstraints = constraints
				}
			}

			// 2. Si no encontró específico, buscar defaults (si existen en el JSON)
			if len(node.RoomConstraints) == 0 {
				if defaultConstraints, ok := d.Constraints["DEFAULTS"]; ok {
					if constraints, ok := defaultConstraints[string(key.Type)]; ok {
						node.RoomConstraints = constraints
					}
				}
			}

			// 3. Fallback lógico si no hay nada definido
			if key.Type == models.LAB {
				node.RequiresLab = true
				if len(node.RoomConstraints) == 0 {
					node.RoomConstraints = []string{"ANY_LAB"}
				}
			}
		}

		// Resolver Duración
		// Depende del tipo y la distribución definida en el Curso
		if course, ok := courseMap[key.CourseID]; ok {
			switch key.Type {
			case models.CAT:
				node.DurationBlocks = course.Distribution.DurationLectures
			case models.LAB:
				node.DurationBlocks = course.Distribution.DurationLabs
			case models.AY:
				node.DurationBlocks = course.Distribution.DurationAssistants
			}
		}

		// Validaciones finales
		if node.DurationBlocks == 0 {
			// Fallback por defecto si la distribución es 0 (error de datos)
			node.DurationBlocks = 1
		}

		result = append(result, *node)
	}

	return result, nil
}
