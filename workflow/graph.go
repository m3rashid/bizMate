package workflow

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"bizMate/repository"
)

// The graph data types live in repository so the sqlc models can use them;
// these aliases keep the engine code readable.
type WorkflowGraph = repository.WorkflowGraph
type WorkflowNode = repository.WorkflowNode
type WorkflowEdge = repository.WorkflowEdge

// ValidateGraph rejects graphs the engine cannot execute: unknown nodes,
// dangling edges, duplicate ids and cycles (detected with Kahn's algorithm).
func ValidateGraph(graph WorkflowGraph) error {
	if len(graph.Nodes) == 0 {
		return errors.New("a workflow graph needs at least one node")
	}
	if len(graph.Nodes) > maxActionsPerRun {
		return fmt.Errorf("a workflow graph can have at most %d nodes", maxActionsPerRun)
	}

	nodes := map[string]WorkflowNode{}
	for _, node := range graph.Nodes {
		if strings.TrimSpace(node.ID) == "" {
			return errors.New("every node needs an id")
		}
		if _, exists := nodes[node.ID]; exists {
			return fmt.Errorf("duplicate node id %q", node.ID)
		}
		if !IsValidAction(node.Type) {
			return fmt.Errorf("unknown node type %q", node.Type)
		}
		if node.Type == ActionBranch {
			return fmt.Errorf("node %q: use an edge condition instead of a branch node", node.ID)
		}
		if node.Join != "" && node.Join != "all" && node.Join != "any" {
			return fmt.Errorf("node %q: join must be all or any", node.ID)
		}
		action := repository.WorkflowAction{Type: node.Type, Config: node.Config}
		if err := validateActions(repository.WorkflowActionList{action}, 1); err != nil {
			return fmt.Errorf("node %q: %w", node.ID, err)
		}
		nodes[node.ID] = node
	}

	indegree := map[string]int{}
	for id := range nodes {
		indegree[id] = 0
	}
	seenEdges := map[string]bool{}
	for _, edge := range graph.Edges {
		if _, ok := nodes[edge.From]; !ok {
			return fmt.Errorf("edge from unknown node %q", edge.From)
		}
		if _, ok := nodes[edge.To]; !ok {
			return fmt.Errorf("edge to unknown node %q", edge.To)
		}
		if edge.From == edge.To {
			return fmt.Errorf("node %q cannot point at itself", edge.From)
		}
		key := edge.From + "->" + edge.To
		if seenEdges[key] {
			return fmt.Errorf("duplicate edge %s", key)
		}
		seenEdges[key] = true
		if edge.When != nil {
			if err := validateConditions(*edge.When); err != nil {
				return fmt.Errorf("edge %s: %w", key, err)
			}
		}
		indegree[edge.To]++
	}

	queue := []string{}
	for id, degree := range indegree {
		if degree == 0 {
			queue = append(queue, id)
		}
	}
	sort.Strings(queue)
	visited := 0
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		visited++
		for _, edge := range graph.Edges {
			if edge.From != id {
				continue
			}
			indegree[edge.To]--
			if indegree[edge.To] == 0 {
				queue = append(queue, edge.To)
			}
		}
	}
	if visited != len(graph.Nodes) {
		return errors.New("workflow graph has a cycle")
	}
	if len(graph.Roots()) == 0 {
		return errors.New("workflow graph has no starting node")
	}
	return nil
}

func ValidateGraphWorkflow(triggerType string, triggerConfig repository.WorkflowTriggerConfig, conditions repository.WorkflowConditionSet, graph WorkflowGraph) error {
	if !IsValidTrigger(triggerType) {
		return fmt.Errorf("unknown trigger %q", triggerType)
	}
	if triggerType == TriggerSchedule {
		if err := validateScheduleConfig(triggerConfig); err != nil {
			return err
		}
	}
	if err := validateConditions(conditions); err != nil {
		return err
	}
	return ValidateGraph(graph)
}

// nodeJoin is the effective join policy of a node.
func nodeJoin(graph WorkflowGraph, id string) string {
	if node, ok := graph.Node(id); ok && node.Join == "any" {
		return "any"
	}
	return "all"
}
