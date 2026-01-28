// Package types defines the data structures for CouchDB _system endpoint responses.
package types

import "encoding/json"

// SystemMetrics represents the JSON response from CouchDB's /_node/{node}/_system endpoint.
type SystemMetrics struct {
	Uptime                  int64                  `json:"uptime"`
	Memory                  Memory                 `json:"memory"`
	RunQueue                int64                  `json:"run_queue"`
	RunQueueDirtyCPU        int64                  `json:"run_queue_dirty_cpu"`
	EtsTableCount           int64                  `json:"ets_table_count"`
	ContextSwitches         int64                  `json:"context_switches"`
	Reductions              int64                  `json:"reductions"`
	GarbageCollectionCount  int64                  `json:"garbage_collection_count"`
	WordsReclaimed          int64                  `json:"words_reclaimed"`
	IOInput                 int64                  `json:"io_input"`
	IOOutput                int64                  `json:"io_output"`
	OSProcCount             int64                  `json:"os_proc_count"`
	StaleProcCount          int64                  `json:"stale_proc_count"`
	ProcessCount            int64                  `json:"process_count"`
	ProcessLimit            int64                  `json:"process_limit"`
	MessageQueues           map[string]interface{} `json:"message_queues"`
	InternalReplicationJobs int64                  `json:"internal_replication_jobs"`
	Distribution            map[string]interface{} `json:"distribution"`
}

// ActiveTask represents one task from CouchDB's /_active_tasks endpoint.
type ActiveTask struct {
	Type           string `json:"type"`
	Database       string `json:"database"`
	DesignDocument string `json:"design_document"`
	Progress       int64  `json:"progress"`
	ChangesDone    int64  `json:"changes_done"`
	TotalChanges   int64  `json:"total_changes"`
	StartedOn      int64  `json:"started_on"`
	UpdatedOn      int64  `json:"updated_on"`
	PID            string `json:"pid"`
	Node           string `json:"node"`
	Status         string `json:"status"`
}

// Memory represents the memory section of the _system response.
type Memory struct {
	Other         int64 `json:"other"`
	Atom          int64 `json:"atom"`
	AtomUsed      int64 `json:"atom_used"`
	Processes     int64 `json:"processes"`
	ProcessesUsed int64 `json:"processes_used"`
	Binary        int64 `json:"binary"`
	Code          int64 `json:"code"`
	Ets           int64 `json:"ets"`
}

// MessageQueueDetailed represents a detailed message queue with statistics.
// Some queues return just an integer, others return this detailed structure.
type MessageQueueDetailed struct {
	Count int64 `json:"count"`
	Min   int64 `json:"min"`
	Max   int64 `json:"max"`
	P50   int64 `json:"50"`
	P90   int64 `json:"90"`
	P99   int64 `json:"99"`
}

// ParseMessageQueue attempts to parse a message queue value.
// It returns either a simple int64 value or a detailed structure.
// The first return value is the simple value (if applicable).
// The second return value is the detailed structure (if applicable).
// The third return value indicates if it's a detailed queue (true) or simple (false).
func ParseMessageQueue(raw interface{}) (int64, *MessageQueueDetailed, bool) {
	switch v := raw.(type) {
	case float64:
		// JSON numbers are parsed as float64 by default
		return int64(v), nil, false
	case int64:
		return v, nil, false
	case int:
		return int64(v), nil, false
	case map[string]interface{}:
		// This is a detailed queue structure
		detailed := &MessageQueueDetailed{}

		// Re-marshal and unmarshal to properly parse the structure
		data, err := json.Marshal(v)
		if err != nil {
			return 0, nil, false
		}
		if err := json.Unmarshal(data, detailed); err != nil {
			return 0, nil, false
		}
		return 0, detailed, true
	default:
		return 0, nil, false
	}
}

// Membership represents the JSON response from CouchDB's /_membership endpoint.
type Membership struct {
	AllNodes     []string `json:"all_nodes"`
	ClusterNodes []string `json:"cluster_nodes"`
}
