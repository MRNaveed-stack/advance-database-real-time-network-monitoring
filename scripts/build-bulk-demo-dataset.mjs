import fs from "node:fs";
import path from "node:path";
import readline from "node:readline";

const ROOT = process.env.RMS_DATASET_ROOT || "C:/rms-datasets/sources";
const OUT = process.env.RMS_BULK_OUTPUT || "C:/rms-datasets/processed/rms-bulk-v1";
const METRICS = 500000;
const LOGS = 200000;
const MARKER = "rms-bulk-v1";
const DEVICE_COUNT = 19;
const DAY = 24 * 60 * 60 * 1000;
const start = process.argv[2];
if (!["sample", "full"].includes(start)) throw new Error("Usage: node scripts/build-bulk-demo-dataset.mjs sample|full");

function findFile(root, predicate) {
  const stack = [root];
  while (stack.length) {
    const current = stack.pop();
    if (!fs.existsSync(current)) continue;
    for (const entry of fs.readdirSync(current, { withFileTypes: true })) {
      const fullPath = path.join(current, entry.name);
      if (entry.isDirectory()) stack.push(fullPath);
      else if (predicate(fullPath)) return fullPath;
    }
  }
  throw new Error("Required public dataset file was not found under " + root);
}

function makeWriter(file) {
  fs.mkdirSync(path.dirname(file), { recursive: true });
  const fd = fs.openSync(file, "w");
  let buffer = "";
  let bytes = 0;
  return {
    write(doc) {
      const line = JSON.stringify(doc) + "\n";
      buffer += line;
      bytes += Buffer.byteLength(line);
      if (buffer.length >= 1024 * 1024) {
        fs.writeSync(fd, buffer);
        buffer = "";
      }
    },
    close() {
      if (buffer) fs.writeSync(fd, buffer);
      fs.closeSync(fd);
      return bytes;
    }
  };
}

const nabPath = findFile(path.join(ROOT, "NAB"), (file) => path.basename(file) === "art_daily_no_noise.csv");
const csvRows = fs.readFileSync(nabPath, "utf8").trim().split(/\r?\n/).slice(1).map((row) => {
  const parts = row.split(",");
  return Number(parts[1]);
}).filter(Number.isFinite);
if (!csvRows.length) throw new Error("NAB artificial sample is empty.");

const gmlPath = findFile(path.join(ROOT, "InternetTopologyZoo"), (file) => path.basename(file).toLowerCase() === "cogentco.gml");
const gml = fs.readFileSync(gmlPath, "utf8");
const nodeIds = [...gml.matchAll(/\bnode\s*\[\s*id\s+(-?\d+)/g)].map((match) => match[1]);
const edgePairs = [...gml.matchAll(/\bedge\s*\[\s*source\s+(-?\d+)\s+target\s+(-?\d+)/g)].map((match) => [match[1], match[2]]);
const adjacency = new Map(nodeIds.map((id) => [id, new Set()]));
for (const [from, to] of edgePairs) {
  if (adjacency.has(from) && adjacency.has(to)) {
    adjacency.get(from).add(to);
    adjacency.get(to).add(from);
  }
}
let selected = [];
for (const root of nodeIds) {
  const seen = new Set([root]);
  const queue = [root];
  for (let i = 0; i < queue.length && queue.length < DEVICE_COUNT; i += 1) {
    for (const next of adjacency.get(queue[i]) || []) {
      if (!seen.has(next)) {
        seen.add(next);
        queue.push(next);
        if (queue.length === DEVICE_COUNT) break;
      }
    }
  }
  if (queue.length === DEVICE_COUNT) {
    selected = queue;
    break;
  }
}
if (selected.length !== DEVICE_COUNT) throw new Error("Cogentco GML has no connected 19-node subgraph.");
const selectedSet = new Set(selected);
const nodeToDevice = new Map(selected.map((id, index) => [id, "bulk-sim-" + String(index + 1).padStart(2, "0")]));
const topology = [];
const parent = new Map([[selected[0], null]]);
const queue = [selected[0]];
for (let i = 0; i < queue.length; i += 1) {
  for (const next of adjacency.get(queue[i]) || []) {
    if (selectedSet.has(next) && !parent.has(next)) {
      parent.set(next, queue[i]);
      queue.push(next);
      topology.push({ from: nodeToDevice.get(queue[i]), to: nodeToDevice.get(next), type: "depends_on" });
    }
  }
}
const treeEdges = new Set(topology.map((edge) => [edge.from, edge.to].sort().join("|")));
const edgeSet = new Set(treeEdges);
for (const [source, target] of edgePairs) {
  if (!selectedSet.has(source) || !selectedSet.has(target)) continue;
  const a = nodeToDevice.get(source);
  const b = nodeToDevice.get(target);
  const key = [a, b].sort().join("|");
  if (edgeSet.has(key)) continue;
  edgeSet.add(key);
  topology.push({ from: a, to: b, type: "connects_to" });
}
if (parent.size !== DEVICE_COUNT) throw new Error("Selected topology could not be oriented into a connected tree.");
fs.mkdirSync(OUT, { recursive: true });
fs.writeFileSync(path.join(OUT, "topology.json"), JSON.stringify({ source: "Internet Topology Zoo Cogentco GML", license: "CC BY 4.0", selectedSourceNodeIds: selected, links: topology }, null, 2));

const logFiles = [];
const walk = [path.join(ROOT, "LogHub-Hadoop")];
while (walk.length) {
  const current = walk.pop();
  if (!fs.existsSync(current)) continue;
  for (const entry of fs.readdirSync(current, { withFileTypes: true })) {
    const fullPath = path.join(current, entry.name);
    if (entry.isDirectory()) walk.push(fullPath);
    else if (entry.isFile() && entry.name.toLowerCase().endsWith(".log")) logFiles.push(fullPath);
  }
}
if (!logFiles.length) throw new Error("No LogHub Hadoop .log files found.");
const severityCounts = { debug: 0, info: 0, notice: 0, warning: 0, error: 0 };
const messageFor = { debug: "Synthetic Hadoop diagnostic template", info: "Synthetic Hadoop task completed template", notice: "Synthetic Hadoop worker status template", warning: "Synthetic Hadoop retry warning template", error: "Synthetic Hadoop task failure template" };
const severityFor = (line) => {
  if (/\b(error|fatal|exception|failed)\b/i.test(line)) return "error";
  if (/\b(warn(?:ing)?)\b/i.test(line)) return "warning";
  if (/\b(debug|trace)\b/i.test(line)) return "debug";
  if (/\b(info|success|completed|finished)\b/i.test(line)) return "info";
  return "notice";
};
for (const file of logFiles) {
  const input = readline.createInterface({ input: fs.createReadStream(file, { encoding: "utf8" }), crlfDelay: Infinity });
  for await (const line of input) severityCounts[severityFor(line)] += 1;
}
const severityOrder = Object.keys(severityCounts);
const severityPool = [];
for (const severity of severityOrder) {
  for (let i = 0; i < Math.min(250, severityCounts[severity]); i += 1) severityPool.push(severity);
}
if (!severityPool.length) severityPool.push("notice");

const now = Date.now();
// The Full stage is an incremental append after the approved 1,000 / 500 sample.
// Keeping the remainder separate avoids resetting the dashboard's already-reviewed sample.
const metricCount = start === "sample" ? 1000 : METRICS - 1000;
const logCount = start === "sample" ? 500 : LOGS - 500;
const metricWriter = makeWriter(path.join(OUT, start + "-metrics.jsonl"));
const queryWriter = makeWriter(path.join(OUT, start + "-query-copy.jsonl"));
const logWriter = makeWriter(path.join(OUT, start + "-logs.jsonl"));
const metricPerDevice = Math.ceil(metricCount / DEVICE_COUNT);
const metricSpan = 15 * DAY;
const logPerDevice = Math.ceil(logCount / DEVICE_COUNT);
const logSpan = 13 * DAY;
const clamp = (n, low, high) => Math.max(low, Math.min(high, n));
const anomalyByDevice = {
  2: { cpuUsage: 94 }, 5: { latencyMs: 420 }, 8: { packetLossPct: 14 },
  11: { memoryUsage: 95 }, 15: { diskUsage: 96 }, 18: { availability: 0 }
};
for (let i = 0; i < metricCount; i += 1) {
  const deviceNumber = (i % DEVICE_COUNT) + 1;
  const sampleNumber = Math.floor(i / DEVICE_COUNT);
  const curve = csvRows[i % csvRows.length];
  const wave = Math.sin((sampleNumber + deviceNumber) * 0.19) * 3;
  const tail = sampleNumber < Math.max(1, Math.floor(metricPerDevice * 0.08));
  const metrics = {
    cpuUsage: clamp(22 + curve * 0.55 + wave, 2, 72),
    memoryUsage: clamp(38 + (curve % 15) + wave / 2, 15, 78),
    diskUsage: clamp(46 + (curve % 18), 20, 82),
    bandwidthIn: Math.round(800000 + Math.abs(curve * 15000) + deviceNumber * 1200),
    bandwidthOut: Math.round(420000 + Math.abs(curve * 9000) + deviceNumber * 700),
    latencyMs: clamp(22 + Math.abs(wave * 3) + deviceNumber, 5, 95),
    packetLossPct: 0,
    availability: 100
  };
  if (tail && anomalyByDevice[deviceNumber]) Object.assign(metrics, anomalyByDevice[deviceNumber]);
  const timestamp = now - Math.round(sampleNumber * metricSpan / metricPerDevice);
  const document = {
    timestamp: { $date: new Date(timestamp).toISOString() },
    metadata: { deviceId: "bulk-sim-" + String(deviceNumber).padStart(2, "0"), sourceType: "simulated", metricGroup: "system", demoSeed: MARKER, synthetic: true, dataset: "Numenta NAB artificialNoAnomaly/art_daily_no_noise.csv" },
    ...metrics,
    schemaVersion: 1
  };
  metricWriter.write(document);
  if (deviceNumber === 1) queryWriter.write(document);
}
const metricBytes = metricWriter.close();
const queryBytes = queryWriter.close();

for (let i = 0; i < logCount; i += 1) {
  const deviceNumber = (i % DEVICE_COUNT) + 1;
  const perDeviceIndex = Math.floor(i / DEVICE_COUNT);
  const severity = severityPool[i % severityPool.length];
  const timestamp = now - Math.round(perDeviceIndex * logSpan / logPerDevice);
  logWriter.write({
    timestamp: { $date: new Date(timestamp).toISOString() },
    deviceId: "bulk-sim-" + String(deviceNumber).padStart(2, "0"),
    source: "app",
    severity,
    message: messageFor[severity],
    fields: { synthetic: true, importId: MARKER, sourceDataset: "LogHub Hadoop", templateKey: severity, rawSourceLineStored: false },
    schemaVersion: 1
  });
}
const logBytes = logWriter.close();
const result = {
  stage: start,
  sourceFiles: { nab: path.basename(nabPath), logHubFiles: logFiles.length, topology: path.basename(gmlPath) },
  sourceLogSeverityCounts: severityCounts,
  imported: { metrics: metricCount, queryCopy: Math.ceil(metricCount / DEVICE_COUNT), logs: logCount, topologyLinks: topology.length },
  generatedBytes: { metrics: metricBytes, queryCopy: queryBytes, logs: logBytes },
  output: OUT
};
fs.writeFileSync(path.join(OUT, start + "-manifest.json"), JSON.stringify(result, null, 2));
console.log(JSON.stringify(result));
