package repository

import "sort"

// WorkflowGraph is the DAG form of a workflow: nodes are actions, edges carry
// the order and optional conditions. It lives here because the sqlc models
// reference it; validation is in the workflow package.
type WorkflowGraph struct {
	Nodes []WorkflowNode `json:"nodes"`
	Edges []WorkflowEdge `json:"edges"`
}

type WorkflowNodePosition struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

type WorkflowNode struct {
	ID     string                 `json:"id"`
	Type   string                 `json:"type"`
	Config map[string]interface{} `json:"config,omitempty"`
	// Position is only for the builder canvas; the engine ignores it.
	Position *WorkflowNodePosition `json:"position,omitempty"`
	// Join decides when a node with several incoming edges runs: all (default)
	// or any.
	Join string `json:"join,omitempty"`
}

type WorkflowEdge struct {
	From string `json:"from"`
	To   string `json:"to"`
	// When gates the edge; nil means always.
	When *WorkflowConditionSet `json:"when,omitempty"`
}

func (graph WorkflowGraph) IsEmpty() bool {
	return len(graph.Nodes) == 0
}

func (graph WorkflowGraph) Node(id string) (WorkflowNode, bool) {
	for _, node := range graph.Nodes {
		if node.ID == id {
			return node, true
		}
	}
	return WorkflowNode{}, false
}

func (graph WorkflowGraph) Outgoing(id string) []WorkflowEdge {
	edges := []WorkflowEdge{}
	for _, edge := range graph.Edges {
		if edge.From == id {
			edges = append(edges, edge)
		}
	}
	return edges
}

func (graph WorkflowGraph) Incoming(id string) []WorkflowEdge {
	edges := []WorkflowEdge{}
	for _, edge := range graph.Edges {
		if edge.To == id {
			edges = append(edges, edge)
		}
	}
	return edges
}

func (graph WorkflowGraph) Roots() []string {
	hasIncoming := map[string]bool{}
	for _, edge := range graph.Edges {
		hasIncoming[edge.To] = true
	}
	roots := []string{}
	for _, node := range graph.Nodes {
		if !hasIncoming[node.ID] {
			roots = append(roots, node.ID)
		}
	}
	sort.Strings(roots)
	return roots
}

// WorkflowDefinition is the full editable definition: what a draft holds and
// what a published version snapshots.
type WorkflowDefinition struct {
	TriggerType   string                `json:"trigger_type"`
	TriggerConfig WorkflowTriggerConfig `json:"trigger_config"`
	Conditions    WorkflowConditionSet  `json:"conditions"`
	Actions       WorkflowActionList    `json:"actions"`
	Graph         WorkflowGraph         `json:"graph"`
}

func (definition WorkflowDefinition) IsEmpty() bool {
	return definition.TriggerType == "" && len(definition.Actions) == 0 && definition.Graph.IsEmpty()
}
