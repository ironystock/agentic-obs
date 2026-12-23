package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"

	"github.com/google/uuid"
	"github.com/ironystock/agentic-obs/v2/internal/storage"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// TasksExtensionID is the official MCP Tasks extension identifier (SEP-2663).
const TasksExtensionID = "io.modelcontextprotocol/tasks"

// TaskGetParams is the JSON-RPC params for `tasks/get`.
type TaskGetParams struct {
	mcpsdk.ParamsBase
	TaskID string `json:"taskId"`
}

// TaskListParams is the JSON-RPC params for `tasks/list`.
type TaskListParams struct {
	mcpsdk.ParamsBase
	Status string `json:"status,omitempty"`
	Limit  int    `json:"limit,omitempty"`
}

// TaskCancelParams is the JSON-RPC params for `tasks/cancel`.
type TaskCancelParams struct {
	mcpsdk.ParamsBase
	TaskID string `json:"taskId"`
}

// TaskResponse is the JSON-RPC result for `tasks/get` and `tasks/cancel`.
type TaskResponse struct {
	mcpsdk.ResultBase
	Task *storage.MCPTask `json:"task"`
}

// TaskListResponse is the JSON-RPC result for `tasks/list`.
type TaskListResponse struct {
	mcpsdk.ResultBase
	Tasks []storage.MCPTask `json:"tasks"`
}

// TaskManager runs and persists durable asynchronous MCP tasks.
type TaskManager struct {
	db     *storage.DB
	logger *slog.Logger

	mu      sync.Mutex
	cancels map[string]context.CancelFunc
	wg      sync.WaitGroup
}

// NewTaskManager constructs a SQLite-backed durable MCP TaskManager.
func NewTaskManager(db *storage.DB, logger *slog.Logger) *TaskManager {
	if logger == nil {
		logger = slog.Default()
	}
	return &TaskManager{
		db:      db,
		logger:  logger.With("component", "mcp.tasks"),
		cancels: make(map[string]context.CancelFunc),
	}
}

// StartTask creates a durable task handle and runs work in a tracked goroutine.
func (tm *TaskManager) StartTask(kind, instance string, input any, work func(ctx context.Context, report func(progress float64, msg string)) (any, error)) (*storage.MCPTask, error) {
	id := "task_" + uuid.NewString()
	inBytes, _ := json.Marshal(input)
	task := storage.MCPTask{
		ID:         id,
		Kind:       kind,
		Instance:   instance,
		Status:     storage.TaskStatusWorking,
		Progress:   0,
		Message:    "started",
		InputJSON:  string(inBytes),
		TTLSeconds: 3600,
	}
	if tm.db != nil {
		if err := tm.db.CreateTask(context.Background(), task); err != nil {
			return nil, err
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	tm.mu.Lock()
	tm.cancels[id] = cancel
	tm.mu.Unlock()

	tm.wg.Add(1)
	go func() {
		defer tm.wg.Done()
		defer func() {
			tm.mu.Lock()
			delete(tm.cancels, id)
			tm.mu.Unlock()
			cancel()
		}()

		report := func(progress float64, msg string) {
			if tm.db != nil {
				_ = tm.db.UpdateTask(context.Background(), id, storage.TaskStatusWorking, progress, msg, "", "")
			}
		}

		res, err := work(ctx, report)
		if tm.db == nil {
			return
		}
		if ctx.Err() != nil {
			_ = tm.db.UpdateTask(context.Background(), id, storage.TaskStatusCancelled, 0, "cancelled", "", ctx.Err().Error())
			return
		}
		if err != nil {
			_ = tm.db.UpdateTask(context.Background(), id, storage.TaskStatusFailed, 1, "failed", "", err.Error())
			return
		}
		resBytes, _ := json.Marshal(res)
		_ = tm.db.UpdateTask(context.Background(), id, storage.TaskStatusCompleted, 1, "completed", string(resBytes), "")
	}()

	return &task, nil
}

// Get returns the current persisted state of taskID.
func (tm *TaskManager) Get(ctx context.Context, taskID string) (*storage.MCPTask, error) {
	if tm.db == nil {
		return nil, fmt.Errorf("task store unavailable")
	}
	return tm.db.GetTask(ctx, taskID)
}

// List returns recent durable tasks.
func (tm *TaskManager) List(ctx context.Context, status string, limit int) ([]storage.MCPTask, error) {
	if tm.db == nil {
		return nil, nil
	}
	return tm.db.ListTasks(ctx, status, limit)
}

// Cancel cancels an in-flight task and marks it cancelled in storage.
func (tm *TaskManager) Cancel(ctx context.Context, taskID string) (*storage.MCPTask, error) {
	tm.mu.Lock()
	cancel, running := tm.cancels[taskID]
	tm.mu.Unlock()
	if running {
		cancel()
	}
	if tm.db == nil {
		return nil, fmt.Errorf("task store unavailable")
	}
	_ = tm.db.UpdateTask(ctx, taskID, storage.TaskStatusCancelled, 0, "cancelled by client", "", "")
	return tm.db.GetTask(ctx, taskID)
}

// CancelAll cancels all running tasks and waits for exit during server shutdown.
func (tm *TaskManager) CancelAll() {
	tm.mu.Lock()
	for _, cancel := range tm.cancels {
		cancel()
	}
	tm.mu.Unlock()
	tm.wg.Wait()
}

func (s *Server) registerTasksExtension() error {
	if err := mcpsdk.AddReceivingCustomMethod(s.mcpServer, "tasks/get",
		func(ctx context.Context, _ *mcpsdk.ServerSession, params *TaskGetParams) (*TaskResponse, error) {
			if params.TaskID == "" {
				return nil, fmt.Errorf("taskId is required")
			}
			task, err := s.tasks.Get(ctx, params.TaskID)
			if err != nil {
				return nil, err
			}
			return &TaskResponse{Task: task}, nil
		}); err != nil {
		return err
	}

	if err := mcpsdk.AddReceivingCustomMethod(s.mcpServer, "tasks/list",
		func(ctx context.Context, _ *mcpsdk.ServerSession, params *TaskListParams) (*TaskListResponse, error) {
			tasks, err := s.tasks.List(ctx, params.Status, params.Limit)
			if err != nil {
				return nil, err
			}
			return &TaskListResponse{Tasks: tasks}, nil
		}); err != nil {
		return err
	}

	return mcpsdk.AddReceivingCustomMethod(s.mcpServer, "tasks/cancel",
		func(ctx context.Context, _ *mcpsdk.ServerSession, params *TaskCancelParams) (*TaskResponse, error) {
			if params.TaskID == "" {
				return nil, fmt.Errorf("taskId is required")
			}
			task, err := s.tasks.Cancel(ctx, params.TaskID)
			if err != nil {
				return nil, err
			}
			return &TaskResponse{Task: task}, nil
		})
}
