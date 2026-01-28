// Package collector implements a Prometheus collector for CouchDB _system metrics.
package collector

import (
	"crypto/sha256"
	"encoding/hex"
	"log"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/feedme/couchdb-system-metrics-exporter/client"
	"github.com/feedme/couchdb-system-metrics-exporter/types"
)

const namespace = "couchdb"

// Labels holds the common labels applied to all metrics.
type Labels struct {
	NodeName    string
	PodName     string
	Namespace   string
	ClusterName string
}

// SystemCollector collects CouchDB _system metrics.
type SystemCollector struct {
	client *client.Client
	labels Labels
	mu     sync.Mutex

	// Metric descriptors - Gauges
	uptime                  *prometheus.Desc
	memoryBytes             *prometheus.Desc
	runQueue                *prometheus.Desc
	runQueueDirtyCPU        *prometheus.Desc
	etsTableCount           *prometheus.Desc
	osProcCount             *prometheus.Desc
	staleProcCount          *prometheus.Desc
	processCount            *prometheus.Desc
	processLimit            *prometheus.Desc
	internalReplicationJobs *prometheus.Desc

	// Metric descriptors - Counters
	contextSwitchesTotal  *prometheus.Desc
	reductionsTotal       *prometheus.Desc
	gcCountTotal          *prometheus.Desc
	gcWordsReclaimedTotal *prometheus.Desc
	ioBytesTotal          *prometheus.Desc

	// Message queue metrics
	messageQueueSize  *prometheus.Desc
	messageQueueCount *prometheus.Desc
	messageQueueMin   *prometheus.Desc
	messageQueueMax   *prometheus.Desc
	messageQueueP50   *prometheus.Desc
	messageQueueP90   *prometheus.Desc
	messageQueueP99   *prometheus.Desc

	// Scrape metrics
	scrapeSuccessful *prometheus.Desc
	scrapeDuration   *prometheus.Desc

	// Active task metrics
	activeTasksScrapeSuccessful        *prometheus.Desc
	activeCompactionTask               *prometheus.Desc
	activeCompactionProgressPercent    *prometheus.Desc
	activeCompactionChangesDone        *prometheus.Desc
	activeCompactionTotalChanges       *prometheus.Desc
	activeCompactionAgeSeconds         *prometheus.Desc
	activeCompactionUpdateAgeSeconds   *prometheus.Desc
	activeCompactionRemainingChanges   *prometheus.Desc
	activeCompactionChangesPerSecond   *prometheus.Desc
	activeCompactionEstimatedRemaining *prometheus.Desc
}

// NewSystemCollector creates a new SystemCollector.
func NewSystemCollector(c *client.Client, labels Labels) *SystemCollector {
	commonLabels := []string{"node_name", "pod_name", "namespace", "cluster_name"}
	activeTaskLabels := append(commonLabels, "task_type", "database_hash", "design_document", "pid")

	return &SystemCollector{
		client: c,
		labels: labels,

		// Gauges
		uptime: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "", "uptime_seconds"),
			"CouchDB node uptime in seconds",
			commonLabels,
			nil,
		),
		memoryBytes: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "", "memory_bytes"),
			"CouchDB memory usage in bytes",
			append(commonLabels, "type"),
			nil,
		),
		runQueue: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "", "run_queue"),
			"Erlang VM run queue length",
			commonLabels,
			nil,
		),
		runQueueDirtyCPU: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "", "run_queue_dirty_cpu"),
			"Erlang VM dirty CPU run queue length",
			commonLabels,
			nil,
		),
		etsTableCount: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "", "ets_table_count"),
			"Number of ETS tables",
			commonLabels,
			nil,
		),
		osProcCount: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "", "os_proc_count"),
			"Number of OS processes spawned by CouchDB",
			commonLabels,
			nil,
		),
		staleProcCount: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "", "stale_proc_count"),
			"Number of stale OS processes",
			commonLabels,
			nil,
		),
		processCount: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "", "process_count"),
			"Number of Erlang processes",
			commonLabels,
			nil,
		),
		processLimit: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "", "process_limit"),
			"Maximum number of Erlang processes allowed",
			commonLabels,
			nil,
		),
		internalReplicationJobs: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "", "internal_replication_jobs"),
			"Number of internal replication jobs",
			commonLabels,
			nil,
		),

		// Counters
		contextSwitchesTotal: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "", "context_switches_total"),
			"Total number of context switches",
			commonLabels,
			nil,
		),
		reductionsTotal: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "", "reductions_total"),
			"Total number of reductions",
			commonLabels,
			nil,
		),
		gcCountTotal: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "", "gc_count_total"),
			"Total number of garbage collections",
			commonLabels,
			nil,
		),
		gcWordsReclaimedTotal: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "", "gc_words_reclaimed_total"),
			"Total number of words reclaimed by garbage collection",
			commonLabels,
			nil,
		),
		ioBytesTotal: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "", "io_bytes_total"),
			"Total I/O bytes",
			append(commonLabels, "direction"),
			nil,
		),

		// Message queue metrics
		messageQueueSize: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "", "message_queue_size"),
			"Size of message queue (for simple queues)",
			append(commonLabels, "queue"),
			nil,
		),
		messageQueueCount: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "", "message_queue_count"),
			"Count of messages in queue (for detailed queues)",
			append(commonLabels, "queue"),
			nil,
		),
		messageQueueMin: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "", "message_queue_min"),
			"Minimum message queue length",
			append(commonLabels, "queue"),
			nil,
		),
		messageQueueMax: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "", "message_queue_max"),
			"Maximum message queue length",
			append(commonLabels, "queue"),
			nil,
		),
		messageQueueP50: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "", "message_queue_p50"),
			"50th percentile of message queue length",
			append(commonLabels, "queue"),
			nil,
		),
		messageQueueP90: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "", "message_queue_p90"),
			"90th percentile of message queue length",
			append(commonLabels, "queue"),
			nil,
		),
		messageQueueP99: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "", "message_queue_p99"),
			"99th percentile of message queue length",
			append(commonLabels, "queue"),
			nil,
		),

		// Scrape metrics
		scrapeSuccessful: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "exporter", "scrape_successful"),
			"Whether the last scrape was successful (1 = success, 0 = failure)",
			commonLabels,
			nil,
		),
		scrapeDuration: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "exporter", "scrape_duration_seconds"),
			"Duration of the last scrape in seconds",
			commonLabels,
			nil,
		),

		// Active task metrics
		activeTasksScrapeSuccessful: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "active_tasks", "scrape_successful"),
			"Whether the last active tasks scrape was successful (1 = success, 0 = failure)",
			commonLabels,
			nil,
		),
		activeCompactionTask: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "", "active_compaction_task"),
			"Active CouchDB compaction task. Value is 1 while the task is present in /_active_tasks",
			activeTaskLabels,
			nil,
		),
		activeCompactionProgressPercent: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "", "active_compaction_progress_percent"),
			"Active CouchDB compaction progress percentage from /_active_tasks",
			activeTaskLabels,
			nil,
		),
		activeCompactionChangesDone: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "", "active_compaction_changes_done"),
			"Number of changes processed by an active CouchDB compaction task",
			activeTaskLabels,
			nil,
		),
		activeCompactionTotalChanges: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "", "active_compaction_total_changes"),
			"Total changes expected for an active CouchDB compaction task",
			activeTaskLabels,
			nil,
		),
		activeCompactionAgeSeconds: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "", "active_compaction_age_seconds"),
			"Age in seconds of an active CouchDB compaction task",
			activeTaskLabels,
			nil,
		),
		activeCompactionUpdateAgeSeconds: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "", "active_compaction_update_age_seconds"),
			"Seconds since an active CouchDB compaction task was last updated",
			activeTaskLabels,
			nil,
		),
		activeCompactionRemainingChanges: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "", "active_compaction_remaining_changes"),
			"Estimated remaining changes for an active CouchDB compaction task",
			activeTaskLabels,
			nil,
		),
		activeCompactionChangesPerSecond: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "", "active_compaction_changes_per_second"),
			"Average changes processed per second since an active CouchDB compaction task started",
			activeTaskLabels,
			nil,
		),
		activeCompactionEstimatedRemaining: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, "", "active_compaction_estimated_remaining_seconds"),
			"Estimated seconds remaining for an active CouchDB compaction task based on average changes per second",
			activeTaskLabels,
			nil,
		),
	}
}

// Describe implements prometheus.Collector.
func (c *SystemCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- c.uptime
	ch <- c.memoryBytes
	ch <- c.runQueue
	ch <- c.runQueueDirtyCPU
	ch <- c.etsTableCount
	ch <- c.osProcCount
	ch <- c.staleProcCount
	ch <- c.processCount
	ch <- c.processLimit
	ch <- c.internalReplicationJobs
	ch <- c.contextSwitchesTotal
	ch <- c.reductionsTotal
	ch <- c.gcCountTotal
	ch <- c.gcWordsReclaimedTotal
	ch <- c.ioBytesTotal
	ch <- c.messageQueueSize
	ch <- c.messageQueueCount
	ch <- c.messageQueueMin
	ch <- c.messageQueueMax
	ch <- c.messageQueueP50
	ch <- c.messageQueueP90
	ch <- c.messageQueueP99
	ch <- c.scrapeSuccessful
	ch <- c.scrapeDuration
	ch <- c.activeTasksScrapeSuccessful
	ch <- c.activeCompactionTask
	ch <- c.activeCompactionProgressPercent
	ch <- c.activeCompactionChangesDone
	ch <- c.activeCompactionTotalChanges
	ch <- c.activeCompactionAgeSeconds
	ch <- c.activeCompactionUpdateAgeSeconds
	ch <- c.activeCompactionRemainingChanges
	ch <- c.activeCompactionChangesPerSecond
	ch <- c.activeCompactionEstimatedRemaining
}

// Collect implements prometheus.Collector.
func (c *SystemCollector) Collect(ch chan<- prometheus.Metric) {
	c.mu.Lock()
	defer c.mu.Unlock()

	// Update node name label from client (in case it was discovered after collector creation)
	c.labels.NodeName = c.client.GetNodeName()

	commonLabelValues := []string{
		c.labels.NodeName,
		c.labels.PodName,
		c.labels.Namespace,
		c.labels.ClusterName,
	}

	// Fetch metrics from CouchDB
	metrics, err := c.client.FetchSystemMetrics()
	if err != nil {
		log.Printf("Error fetching system metrics: %v", err)
		ch <- prometheus.MustNewConstMetric(c.scrapeSuccessful, prometheus.GaugeValue, 0, commonLabelValues...)
	} else {
		ch <- prometheus.MustNewConstMetric(c.scrapeSuccessful, prometheus.GaugeValue, 1, commonLabelValues...)

		// Emit gauge metrics
		ch <- prometheus.MustNewConstMetric(c.uptime, prometheus.GaugeValue, float64(metrics.Uptime), commonLabelValues...)
		ch <- prometheus.MustNewConstMetric(c.runQueue, prometheus.GaugeValue, float64(metrics.RunQueue), commonLabelValues...)
		ch <- prometheus.MustNewConstMetric(c.runQueueDirtyCPU, prometheus.GaugeValue, float64(metrics.RunQueueDirtyCPU), commonLabelValues...)
		ch <- prometheus.MustNewConstMetric(c.etsTableCount, prometheus.GaugeValue, float64(metrics.EtsTableCount), commonLabelValues...)
		ch <- prometheus.MustNewConstMetric(c.osProcCount, prometheus.GaugeValue, float64(metrics.OSProcCount), commonLabelValues...)
		ch <- prometheus.MustNewConstMetric(c.staleProcCount, prometheus.GaugeValue, float64(metrics.StaleProcCount), commonLabelValues...)
		ch <- prometheus.MustNewConstMetric(c.processCount, prometheus.GaugeValue, float64(metrics.ProcessCount), commonLabelValues...)
		ch <- prometheus.MustNewConstMetric(c.processLimit, prometheus.GaugeValue, float64(metrics.ProcessLimit), commonLabelValues...)
		ch <- prometheus.MustNewConstMetric(c.internalReplicationJobs, prometheus.GaugeValue, float64(metrics.InternalReplicationJobs), commonLabelValues...)

		// Emit memory metrics with type label
		c.emitMemoryMetrics(ch, metrics.Memory, commonLabelValues)

		// Emit counter metrics
		ch <- prometheus.MustNewConstMetric(c.contextSwitchesTotal, prometheus.CounterValue, float64(metrics.ContextSwitches), commonLabelValues...)
		ch <- prometheus.MustNewConstMetric(c.reductionsTotal, prometheus.CounterValue, float64(metrics.Reductions), commonLabelValues...)
		ch <- prometheus.MustNewConstMetric(c.gcCountTotal, prometheus.CounterValue, float64(metrics.GarbageCollectionCount), commonLabelValues...)
		ch <- prometheus.MustNewConstMetric(c.gcWordsReclaimedTotal, prometheus.CounterValue, float64(metrics.WordsReclaimed), commonLabelValues...)

		// Emit I/O metrics with direction label
		ch <- prometheus.MustNewConstMetric(c.ioBytesTotal, prometheus.CounterValue, float64(metrics.IOInput), append(commonLabelValues, "input")...)
		ch <- prometheus.MustNewConstMetric(c.ioBytesTotal, prometheus.CounterValue, float64(metrics.IOOutput), append(commonLabelValues, "output")...)

		// Emit message queue metrics
		c.emitMessageQueueMetrics(ch, metrics.MessageQueues, commonLabelValues)
	}

	// Emit active compaction task metrics independently from _system metrics.
	activeTasks, err := c.client.FetchActiveTasks()
	if err != nil {
		log.Printf("Error fetching active tasks: %v", err)
		ch <- prometheus.MustNewConstMetric(c.activeTasksScrapeSuccessful, prometheus.GaugeValue, 0, commonLabelValues...)
		return
	}
	ch <- prometheus.MustNewConstMetric(c.activeTasksScrapeSuccessful, prometheus.GaugeValue, 1, commonLabelValues...)
	c.emitActiveCompactionMetrics(ch, activeTasks, commonLabelValues)
}

// emitMemoryMetrics emits memory metrics with the type label.
func (c *SystemCollector) emitMemoryMetrics(ch chan<- prometheus.Metric, mem types.Memory, commonLabelValues []string) {
	memoryTypes := map[string]int64{
		"other":          mem.Other,
		"atom":           mem.Atom,
		"atom_used":      mem.AtomUsed,
		"processes":      mem.Processes,
		"processes_used": mem.ProcessesUsed,
		"binary":         mem.Binary,
		"code":           mem.Code,
		"ets":            mem.Ets,
	}

	for memType, value := range memoryTypes {
		ch <- prometheus.MustNewConstMetric(
			c.memoryBytes,
			prometheus.GaugeValue,
			float64(value),
			append(commonLabelValues, memType)...,
		)
	}
}

// emitMessageQueueMetrics emits message queue metrics.
func (c *SystemCollector) emitMessageQueueMetrics(ch chan<- prometheus.Metric, queues map[string]interface{}, commonLabelValues []string) {
	for queueName, queueValue := range queues {
		simpleValue, detailed, isDetailed := types.ParseMessageQueue(queueValue)

		if isDetailed && detailed != nil {
			// Emit detailed queue metrics
			queueLabels := append(commonLabelValues, queueName)
			ch <- prometheus.MustNewConstMetric(c.messageQueueCount, prometheus.GaugeValue, float64(detailed.Count), queueLabels...)
			ch <- prometheus.MustNewConstMetric(c.messageQueueMin, prometheus.GaugeValue, float64(detailed.Min), queueLabels...)
			ch <- prometheus.MustNewConstMetric(c.messageQueueMax, prometheus.GaugeValue, float64(detailed.Max), queueLabels...)
			ch <- prometheus.MustNewConstMetric(c.messageQueueP50, prometheus.GaugeValue, float64(detailed.P50), queueLabels...)
			ch <- prometheus.MustNewConstMetric(c.messageQueueP90, prometheus.GaugeValue, float64(detailed.P90), queueLabels...)
			ch <- prometheus.MustNewConstMetric(c.messageQueueP99, prometheus.GaugeValue, float64(detailed.P99), queueLabels...)
		} else {
			// Emit simple queue size metric
			queueLabels := append(commonLabelValues, queueName)
			ch <- prometheus.MustNewConstMetric(c.messageQueueSize, prometheus.GaugeValue, float64(simpleValue), queueLabels...)
		}
	}
}

// emitActiveCompactionMetrics emits per-task metrics for database and view compactions.
func (c *SystemCollector) emitActiveCompactionMetrics(ch chan<- prometheus.Metric, tasks []types.ActiveTask, commonLabelValues []string) {
	now := time.Now().Unix()

	for _, task := range tasks {
		if !isCompactionTask(task.Type) {
			continue
		}

		// /_active_tasks may include tasks from every node in the cluster. Because
		// this exporter runs as a sidecar on each CouchDB pod, only emit tasks that
		// belong to this sidecar's CouchDB node to avoid duplicate series.
		if task.Node != "" && c.labels.NodeName != "" && task.Node != c.labels.NodeName {
			continue
		}

		ageSeconds := secondsSince(now, task.StartedOn)
		updateAgeSeconds := secondsSince(now, task.UpdatedOn)
		remainingChanges := task.TotalChanges - task.ChangesDone
		if remainingChanges < 0 {
			remainingChanges = 0
		}

		changesPerSecond := 0.0
		estimatedRemainingSeconds := 0.0
		if ageSeconds > 0 && task.ChangesDone > 0 {
			changesPerSecond = float64(task.ChangesDone) / float64(ageSeconds)
			if changesPerSecond > 0 {
				estimatedRemainingSeconds = float64(remainingChanges) / changesPerSecond
			}
		}

		taskLabelValues := append(commonLabelValues,
			task.Type,
			hashLabel(task.Database),
			emptyLabelValue(task.DesignDocument),
			emptyLabelValue(task.PID),
		)

		ch <- prometheus.MustNewConstMetric(c.activeCompactionTask, prometheus.GaugeValue, 1, taskLabelValues...)
		ch <- prometheus.MustNewConstMetric(c.activeCompactionProgressPercent, prometheus.GaugeValue, float64(task.Progress), taskLabelValues...)
		ch <- prometheus.MustNewConstMetric(c.activeCompactionChangesDone, prometheus.GaugeValue, float64(task.ChangesDone), taskLabelValues...)
		ch <- prometheus.MustNewConstMetric(c.activeCompactionTotalChanges, prometheus.GaugeValue, float64(task.TotalChanges), taskLabelValues...)
		ch <- prometheus.MustNewConstMetric(c.activeCompactionAgeSeconds, prometheus.GaugeValue, float64(ageSeconds), taskLabelValues...)
		ch <- prometheus.MustNewConstMetric(c.activeCompactionUpdateAgeSeconds, prometheus.GaugeValue, float64(updateAgeSeconds), taskLabelValues...)
		ch <- prometheus.MustNewConstMetric(c.activeCompactionRemainingChanges, prometheus.GaugeValue, float64(remainingChanges), taskLabelValues...)
		ch <- prometheus.MustNewConstMetric(c.activeCompactionChangesPerSecond, prometheus.GaugeValue, changesPerSecond, taskLabelValues...)
		ch <- prometheus.MustNewConstMetric(c.activeCompactionEstimatedRemaining, prometheus.GaugeValue, estimatedRemainingSeconds, taskLabelValues...)
	}
}

func isCompactionTask(taskType string) bool {
	return taskType == "database_compaction" || taskType == "view_compaction"
}

func secondsSince(now, timestamp int64) int64 {
	if timestamp <= 0 || now <= timestamp {
		return 0
	}
	return now - timestamp
}

func hashLabel(value string) string {
	if value == "" {
		return "unknown"
	}
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])[:16]
}

func emptyLabelValue(value string) string {
	if value == "" {
		return "none"
	}
	return value
}

// UpdateLabels updates the common labels (useful if node name is discovered after creation).
func (c *SystemCollector) UpdateLabels(labels Labels) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.labels = labels
}
