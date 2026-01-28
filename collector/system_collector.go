// Package collector implements a Prometheus collector for CouchDB _system metrics.
package collector

import (
	"log"
	"sync"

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
}

// NewSystemCollector creates a new SystemCollector.
func NewSystemCollector(c *client.Client, labels Labels) *SystemCollector {
	commonLabels := []string{"node_name", "pod_name", "namespace", "cluster_name"}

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
		return
	}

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

// UpdateLabels updates the common labels (useful if node name is discovered after creation).
func (c *SystemCollector) UpdateLabels(labels Labels) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.labels = labels
}
