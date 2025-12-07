package solver

import (
	"fmt"
	"sort"
	"strings"
	"timetabling/internal/models"
)

// Solucion: Mapa de EventID -> TimeSlot (Color)
type Schedule map[int]int

// AdjacencyGraph graph[i] = list of neighbors (indices in the list of events)
type AdjacencyGraph [][]int

// Solve ejecuta el algoritmo de coloración (DSATUR) para asignar bloques horarios.
// Retorna un mapa de EventID -> Bloque (0-indexed o 1-indexed según convención)
func Solve(events []models.EventInstance, courses []models.Course) (Schedule, error) {
	// 1. Construir Grafo de Conflictos
	// Necesitamos mapeo rápido de CourseID -> Course para chequear requirements
	courseMap := make(map[int]models.Course)
	for _, c := range courses {
		courseMap[c.ID] = c
	}

	n := len(events)
	adj := make(AdjacencyGraph, n)

	// O(N^2) comparison - puede ser lento si N es muy grande, pero N~800 es manejable (640k ops)
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			if AreConflicting(&events[i], &events[j], courseMap) {
				adj[i] = append(adj[i], j)
				adj[j] = append(adj[j], i)
			}
		}
	}

	// 4. Asignar Horarios (Graph Coloring - DSATUR with Soft Constraints)
	colors, err := dsaturInfo(n, adj, events) // Assuming 'n' is the correct first argument, and 'events' is the third.
	if err != nil {
		return nil, err
	}

	// 3. Convertir slice de colores a Schedule map
	schedule := make(Schedule)
	for i, color := range colors {
		schedule[events[i].ID] = color
	}

	return schedule, nil
}

// RoomAssignment maps EventID -> RoomID
type RoomAssignment map[int]int

// AssignRooms asigna salas a los eventos ya programados en bloques horarios.
func AssignRooms(schedule Schedule, events []models.EventInstance, rooms map[int]models.Room) (RoomAssignment, []error) {
	assignment := make(RoomAssignment)
	var errs []error

	// Agrupar eventos por bloque horario
	eventsByTime := make(map[int][]*models.EventInstance)
	eventMap := make(map[int]*models.EventInstance) // ID lookup
	for i := range events {
		ev := &events[i]
		eventMap[ev.ID] = ev

		timeSlot, ok := schedule[ev.ID]
		if !ok {
			continue // Should not happen
		}
		eventsByTime[timeSlot] = append(eventsByTime[timeSlot], ev)
	}

	// Procesar cada bloque independientemente
	for slot, slotEvents := range eventsByTime {
		// 1. Ordenar eventos por tamaño descendente (Heurística: Fitting Hardest First)
		// Aunque en Bin Packing 'Best Fit' puro no requiere orden, 'Best Fit Decreasing' es mejor.
		sort.Slice(slotEvents, func(i, j int) bool {
			return slotEvents[i].EventSize > slotEvents[j].EventSize
		})

		// Trackear salas ocupadas en este bloque
		occupiedRooms := make(map[int]bool)

		for _, ev := range slotEvents {
			// Buscar candidata "Best Fit": La sala más pequeña donde quepa y cumpla constraints
			var bestRoom *models.Room
			minWaste := 1000000 // Infinito

			for _, room := range rooms {
				// ID es map key key, pero aquí iteramos values.
				// range over map is random order, ok for exhaust search.
				r := room // copy for pointer safety if needed, models.Room is struct

				if occupiedRooms[r.ID] {
					continue
				}

				// Check Capacity (Strict)
				if r.Capacity < ev.EventSize {
					continue
				}

				// Check Constraints
				if !checkRoomConstraints(ev, &r) {
					continue
				}

				// Calcular Desperdicio
				waste := r.Capacity - ev.EventSize
				if waste < minWaste {
					minWaste = waste
					bestRoom = &r
				}
			}

			if bestRoom != nil {
				assignment[ev.ID] = bestRoom.ID
				occupiedRooms[bestRoom.ID] = true
			} else {
				// DUD List equivalent
				errs = append(errs, fmt.Errorf("TimeSlot %d: Could not find room for Event %d (Size %d, Type %s)", slot, ev.ID, ev.EventSize, ev.Type))
			}
		}
	}

	return assignment, errs
}

func checkRoomConstraints(ev *models.EventInstance, room *models.Room) bool {
	// 1. Check Constraint específico (Strings de nombres o tags)
	if len(ev.RoomConstraints) > 0 {
		match := false
		for _, constraint := range ev.RoomConstraints {
			// A. Match por Nombre Exacto (ej. "LAB D")
			if strings.EqualFold(constraint, room.Code) { // room.Code == room.Name currently
				match = true
				break
			}
			// B. Match Genérico (ej. "ANY_LAB")
			if constraint == "ANY_LAB" {
				for _, tag := range room.Tags {
					if tag == "LAB" {
						match = true
						break
					}
				}
			}
			// C. Match Genérico Classroom
			if constraint == "ANY_CLASSROOM" {
				for _, tag := range room.Tags {
					if tag == "CLASSROOM" {
						match = true
						break
					}
				}
			}
			if match {
				break
			}
		}
		if !match {
			return false
		}
	} else {
		// Si no hay constraints explícitos, por defecto CATEDRA/AYUDANTE va a CLASSROOM?
		// O permitimos cualquier sala?
		// El usuario dijo "evitar siempre los labs para estas clases salvo que se indique".
		// Si ev.RequiresLab es falso, NO usar sala con TAG "LAB".
		isLabRoom := false
		for _, tag := range room.Tags {
			if tag == "LAB" {
				isLabRoom = true
				break
			}
		}

		if !ev.RequiresLab && isLabRoom {
			return false
		}
	}
	return true
}

// AreConflicting determina si dos eventos no pueden ocurrir simultáneamente
func AreConflicting(e1, e2 *models.EventInstance, courseMap map[int]models.Course) bool {
	// A. Mismo Profesor (Profesor asignado a dos eventos a la vez)
	// Comprobar intersección de listas de IDs
	if len(e1.TeacherIDs) > 0 && len(e2.TeacherIDs) > 0 {
		for _, t1 := range e1.TeacherIDs {
			for _, t2 := range e2.TeacherIDs {
				if t1 == t2 {
					return true
				}
			}
		}
	}

	// B. Conflicto de Estudiantes (Requisito Curricular)
	// Si los cursos pertenecen al mismo semestre de la misma carrera, asumimos conflicto.

	// Excepción Crítica: Si es el MISMO CURSO (distintas secciones), NO hay conflicto de estudiantes.
	// Los estudiantes eligen una sección u otra. Pueden ser paralelas.
	if e1.CourseID == e2.CourseID {
		return false
	}

	c1 := courseMap[e1.CourseID]
	c2 := courseMap[e2.CourseID]

	// Optimización: Si es el mismo curso+misma sección, obvio no chocan consigo mismo
	// (pero estamos comparando eventos distintos).
	// Si es el Mismo Curso (ej. Cátedra vs Laboratorio del mismo curso),
	// usualmente NO deben topar, salvo que sea una sección distinta que corre en paralelo.
	// Pero asumamos hard constraint: Mismo curso nunca topa consigo mismo (secciones distintas compiten por recursos si son misma sala, pero aqui estamos viendo timeslots).
	// Espera, seccion 1 Catedra y Seccion 2 Evaluacion pueden ser simultaneas.
	// Pero Seccion 1 Catedra y Seccion 1 Lab NO pueden ser simultaneas (mismos alumnos).
	// Simplificación: Chequear si comparten (Carrera, Semestre).

	for _, r1 := range c1.Requirements {
		for _, r2 := range c2.Requirements {
			// Si coinciden en Carrera y Semestre -> Conflicto (mismos alumnos)
			if r1.Major == r2.Major && r1.Semester == r2.Semester {
				return true
			}
		}
	}

	return false
}

// Estructura auxiliar para DSATUR
type nodeInfo struct {
	index      int
	degree     int
	saturation int
	colored    bool
	color      int
}

// dsaturInfo implementa el algoritmo DSATUR con Soft Constraints
func dsaturInfo(n int, adj AdjacencyGraph, events []models.EventInstance) ([]int, error) {
	nodes := make([]*nodeInfo, n)
	for i := 0; i < n; i++ {
		nodes[i] = &nodeInfo{
			index:  i,
			degree: len(adj[i]),
		}
	}

	// Lista de nodos no coloreados
	uncoloredCount := n

	// Max color utilizado
	// maxColor := 0

	for uncoloredCount > 0 {
		// 1. Elegir nodo con mayor saturación (desempate: mayor grado)
		var bestNode *nodeInfo
		maxSat := -1
		maxDeg := -1

		for _, node := range nodes {
			if node.colored {
				continue
			}
			if node.saturation > maxSat {
				maxSat = node.saturation
				maxDeg = node.degree
				bestNode = node
			} else if node.saturation == maxSat {
				if node.degree > maxDeg {
					maxDeg = node.degree
					bestNode = node
				}
			}
		}

		if bestNode == nil {
			break // Should not happen
		}

		bestNode.colored = true
		uncoloredCount--

		// 2. Asignar el MEJOR color posible (Soft Constraints)
		// Buscar colores usados por vecinos (Hard Constraints)
		usedColors := make(map[int]bool)
		for _, neighborIdx := range adj[bestNode.index] {
			neighbor := nodes[neighborIdx]
			if neighbor.colored {
				usedColors[neighbor.color] = true
			}
		}

		// Evaluar colores del 1 al 35
		bestColor := 0
		minCost := 10000000

		// Contexto para soft constraints
		event := events[bestNode.index]

		for c := 1; c <= 35; c++ {
			if usedColors[c] {
				continue
			}

			// Calcular costo de este color para este evento
			cost := calculateColorCost(c, event, nodes, events)

			// Tie-breaker: Pref lower colors (compactness)
			if cost < minCost {
				minCost = cost
				bestColor = c
			}
		}

		if bestColor == 0 {
			// Failed to assign within 35 blocks
			// Assign color 0 (unassigned)
			bestNode.color = 0
			continue
		}

		bestNode.color = bestColor

		// 3. Actualizar saturación de vecinos
		for _, neighborIdx := range adj[bestNode.index] {
			neighbor := nodes[neighborIdx]
			if !neighbor.colored {
				// Incrementar saturación solo si este color es nuevo para el vecino
				// Para hacer esto eficiente, deberíamos trackear qué colores ve cada vecino.
				// Una forma simple (aunque O(deg * color)): Recalcular o mantener set.
				// Simplificación para DSATUR Standard:
				// Saturation = count of distinct colors in neighborhood.
				// Aqui, sabemos que acabamos de asignar 'color'.
				// Si el vecino NO tenía 'color' en su vecindad, incrementamos su saturación.
				alreadySawColor := false
				for _, secondaryNIdx := range adj[neighborIdx] {
					secN := nodes[secondaryNIdx]
					if secN.colored && secN.color == bestColor && secN.index != bestNode.index {
						alreadySawColor = true
						break
					}
				}
				if !alreadySawColor {
					neighbor.saturation++
				}
			}
		}
	}

	// Result slice
	result := make([]int, n)
	for i, node := range nodes {
		result[i] = node.color
	}
	return result, nil
}

// calculateColorCost retorna un puntaje para usar el color 'c' en el 'event'.
// Menor puntaje es mejor.
func calculateColorCost(c int, event models.EventInstance, nodes []*nodeInfo, events []models.EventInstance) int {
	cost := c // Base cost: prefer earlier slots (compactness)

	// Soft Constraint 1: Ayudantias prefer Wednesdays (Slots 15-21)
	if event.Type == models.AY {
		if c >= 15 && c <= 21 {
			// Good! No penalty (or negative penalty to force it)
			cost -= 100
		} else {
			// Bad.
			cost += 50
		}
	}

	// Soft Constraint 2: Spread Sections (Same Course != Same Slot)
	// Check if any other event of same CourseID is already assigned this color 'c'
	// Esta verificación es costosa O(N). Optimización: Precalcular mapa de CourseID -> [AssignedSlots]
	// o iterar solo coloring actual.
	// DSATUR es iterativo, solo podemos ver nodos ya coloreados.
	for _, node := range nodes {
		if node.colored && node.color == c {
			otherEvent := events[node.index]
			if otherEvent.CourseID == event.CourseID {
				// Same Course, Same Time -> Penalty!
				cost += 500 // High penalty! We really want to spread sections
			}
		}
	}

	// Soft Constraint 3: Lecture Spreading (Mon-Thu, Tue-Fri)
	// Si es Catedra, buscar si hay otra Catedra del mismo curso ya asignada.
	if event.Type == models.CAT {
		var otherSlot int = 0
		for _, node := range nodes {
			if node.colored {
				otherEvent := events[node.index]
				if otherEvent.CourseID == event.CourseID && otherEvent.Type == models.CAT {
					otherSlot = node.color
					break // Found the sibling lecture
				}
			}
		}

		if otherSlot > 0 {
			diff := c - otherSlot
			if diff < 0 {
				diff = -diff
			}

			// Ideal gap: ~3 days (21 slots).
			// Si diff es muy chico (ej 1 bloque, o mismo dia < 7 bloques), penalty.
			if diff < 15 { // Less than 2 days apart
				cost += 200
			}
		}
	}

	return cost
}
