// Package service provides package functionality.
package service

import (
	"fmt"

	"github.com/Tencent/bk-env-governance/internal/task/engine"
)

// DAGBuilder constructs a project-owned workflow DAG from task definitions.
type DAGBuilder struct {
	workflowID string
	tasks      []*engine.WorkflowTaskDef
	taskIndex  map[string]int
}

// NewDAGBuilder creates a DAG builder for the given workflow ID.
func NewDAGBuilder(workflowID string) *DAGBuilder {
	return &DAGBuilder{
		workflowID: workflowID,
		tasks:      make([]*engine.WorkflowTaskDef, 0),
		taskIndex:  make(map[string]int),
	}
}

// AddTask appends a workflow task definition to the DAG being built.
func (b *DAGBuilder) AddTask(task *engine.WorkflowTaskDef) error {
	if task == nil {
		return fmt.Errorf("task cannot be nil")
	}
	if task.Name == "" {
		return fmt.Errorf("task name is required")
	}
	if _, exists := b.taskIndex[task.Name]; exists {
		return fmt.Errorf("duplicate task name: %s", task.Name)
	}
	b.taskIndex[task.Name] = len(b.tasks)
	b.tasks = append(b.tasks, task)
	return nil
}

// AddDependency records that taskName depends on dependsOn.
func (b *DAGBuilder) AddDependency(taskName, dependsOn string) error {
	taskIdx, taskExists := b.taskIndex[taskName]
	if !taskExists {
		return fmt.Errorf("task not found: %s", taskName)
	}
	depIdx, depExists := b.taskIndex[dependsOn]
	if !depExists {
		return fmt.Errorf("dependency task not found: %s", dependsOn)
	}
	if taskName == dependsOn {
		return fmt.Errorf("task cannot depend on itself: %s", taskName)
	}

	task := b.tasks[taskIdx]
	for _, dep := range task.DependOn {
		if dep == dependsOn {
			return nil
		}
	}
	task.DependOn = append(task.DependOn, b.tasks[depIdx].Name)
	return nil
}

// Build validates the DAG and returns a detached workflow DAG value.
func (b *DAGBuilder) Build() (*engine.WorkflowDAG, error) {
	if len(b.tasks) == 0 {
		return nil, fmt.Errorf("DAG must contain at least one task")
	}
	if err := b.validateNoCycles(); err != nil {
		return nil, fmt.Errorf("circular dependency detected: %w", err)
	}
	tasks := make([]engine.WorkflowTaskDef, len(b.tasks))
	for i, task := range b.tasks {
		tasks[i] = *task
	}
	return &engine.WorkflowDAG{
		ID:    b.workflowID,
		Name:  b.workflowID,
		Tasks: tasks,
	}, nil
}

func (b *DAGBuilder) validateNoCycles() error {
	adjacency := make(map[string][]string)
	for _, task := range b.tasks {
		adjacency[task.Name] = task.DependOn
	}
	visited := make(map[string]int)
	var dfs func(taskName string) error
	dfs = func(taskName string) error {
		if visited[taskName] == 1 {
			return fmt.Errorf("cycle involving task: %s", taskName)
		}
		if visited[taskName] == 2 {
			return nil
		}
		visited[taskName] = 1
		for _, dep := range adjacency[taskName] {
			if err := dfs(dep); err != nil {
				return err
			}
		}
		visited[taskName] = 2
		return nil
	}
	for _, task := range b.tasks {
		if visited[task.Name] == 0 {
			if err := dfs(task.Name); err != nil {
				return err
			}
		}
	}
	return nil
}

// GetTaskCount returns the number of tasks currently tracked by the builder.
func (b *DAGBuilder) GetTaskCount() int {
	return len(b.tasks)
}

// HasTask reports whether a task with the given name exists in the builder.
func (b *DAGBuilder) HasTask(taskName string) bool {
	_, exists := b.taskIndex[taskName]
	return exists
}

// GetTask returns the task definition registered under the given name.
func (b *DAGBuilder) GetTask(taskName string) (*engine.WorkflowTaskDef, error) {
	idx, exists := b.taskIndex[taskName]
	if !exists {
		return nil, fmt.Errorf("task not found: %s", taskName)
	}
	return b.tasks[idx], nil
}

// ComponentTaskBuilder builds a component-instance workflow task definition.
type ComponentTaskBuilder struct {
	taskName      string
	componentID   string
	componentType string
	action        string
	pluginName    string
	config        map[string]any
	credentials   map[string]any
	dependsOn     []string
}

// NewComponentTaskBuilder creates a task builder for a component workflow task.
func NewComponentTaskBuilder(taskName string) *ComponentTaskBuilder {
	return &ComponentTaskBuilder{
		taskName:    taskName,
		config:      make(map[string]any),
		credentials: make(map[string]any),
		dependsOn:   make([]string, 0),
	}
}

// WithComponent sets the component identity for the task being built.
func (b *ComponentTaskBuilder) WithComponent(componentID, componentType string) *ComponentTaskBuilder {
	b.componentID = componentID
	b.componentType = componentType
	return b
}

// WithAction sets the component action name for the task.
func (b *ComponentTaskBuilder) WithAction(action string) *ComponentTaskBuilder {
	b.action = action
	return b
}

// WithPlugin sets the plugin service used to execute the task.
func (b *ComponentTaskBuilder) WithPlugin(pluginName string) *ComponentTaskBuilder {
	b.pluginName = pluginName
	return b
}

// WithConfig sets the component configuration payload for the task.
func (b *ComponentTaskBuilder) WithConfig(config map[string]any) *ComponentTaskBuilder {
	b.config = config
	return b
}

// WithCredentials sets the credentials payload for the task.
func (b *ComponentTaskBuilder) WithCredentials(credentials map[string]any) *ComponentTaskBuilder {
	b.credentials = credentials
	return b
}

// DependsOn appends a prerequisite task name for the task being built.
func (b *ComponentTaskBuilder) DependsOn(taskName string) *ComponentTaskBuilder {
	b.dependsOn = append(b.dependsOn, taskName)
	return b
}

// Build validates the builder state and returns a workflow task definition.
func (b *ComponentTaskBuilder) Build() (*engine.WorkflowTaskDef, error) {
	if b.taskName == "" {
		return nil, fmt.Errorf("task name is required")
	}
	if b.componentID == "" {
		return nil, fmt.Errorf("component ID is required")
	}
	if b.action == "" {
		return nil, fmt.Errorf("action is required")
	}
	return &engine.WorkflowTaskDef{
		Name:       b.taskName,
		DependOn:   b.dependsOn,
		ActionName: "ComponentInstance",
		Params: map[string]any{
			"component_id":   b.componentID,
			"component_type": b.componentType,
			"action":         b.action,
			"plugin_service": b.pluginName,
			"config":         b.config,
			"credentials":    b.credentials,
		},
	}, nil
}

// BuildDAGFromComponentSpecs converts component task specs into a workflow DAG.
func BuildDAGFromComponentSpecs(workflowID string, specs []*ComponentInstanceSpec) (*engine.WorkflowDAG, error) {
	builder := NewDAGBuilder(workflowID)
	for _, spec := range specs {
		task, err := NewComponentTaskBuilder(spec.InstanceID).
			WithComponent(spec.ComponentID, spec.ComponentType).
			WithAction(spec.Action).
			WithPlugin(spec.PluginService).
			WithConfig(spec.Config).
			WithCredentials(spec.Credentials).
			Build()
		if err != nil {
			return nil, err
		}
		task.DependOn = append(task.DependOn, spec.Dependencies...)
		if err := builder.AddTask(task); err != nil {
			return nil, err
		}
	}
	return builder.Build()
}

// BuildDAGFromStepSpecs converts step specs into a workflow DAG.
func BuildDAGFromStepSpecs(workflowID string, steps []*StepSpec) (*engine.WorkflowDAG, error) {
	builder := NewDAGBuilder(workflowID)
	for _, step := range steps {
		task := &engine.WorkflowTaskDef{
			Name:       step.StepKey,
			DependOn:   append([]string(nil), step.Dependencies...),
			ActionName: step.ActionType,
			Params:     step.Params,
		}
		if err := builder.AddTask(task); err != nil {
			return nil, err
		}
	}
	return builder.Build()
}

// CreateLinearDAG builds a DAG where each task depends on the previous task.
func CreateLinearDAG(workflowID string, taskNames []string) (*engine.WorkflowDAG, error) {
	if len(taskNames) == 0 {
		return nil, fmt.Errorf("taskNames cannot be empty")
	}
	builder := NewDAGBuilder(workflowID)
	for _, name := range taskNames {
		task := &engine.WorkflowTaskDef{Name: name}
		if err := builder.AddTask(task); err != nil {
			return nil, err
		}
	}
	for i := 1; i < len(taskNames); i++ {
		if err := builder.AddDependency(taskNames[i], taskNames[i-1]); err != nil {
			return nil, err
		}
	}
	return builder.Build()
}

// CreateParallelDAG builds a DAG where all tasks can run in parallel.
func CreateParallelDAG(workflowID string, taskNames []string) (*engine.WorkflowDAG, error) {
	if len(taskNames) == 0 {
		return nil, fmt.Errorf("taskNames cannot be empty")
	}
	builder := NewDAGBuilder(workflowID)
	for _, name := range taskNames {
		if err := builder.AddTask(&engine.WorkflowTaskDef{Name: name}); err != nil {
			return nil, err
		}
	}
	return builder.Build()
}
