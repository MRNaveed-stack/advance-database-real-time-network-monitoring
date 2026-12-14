// Index inspection, covered query, explain statistics, hint, and safe create/drop examples.
const d = db.getSiblingDB("rms_demo");
printjson(d.devices.getIndexes());
printjson(d.devices.find({ deviceId: "router-01" }, { _id: 0, deviceId: 1 }).explain("executionStats"));
printjson(d.devices.find({ sourceType: "simulated", status: "up" }, { _id: 0, sourceType: 1, status: 1 }).hint("_id_").explain("executionStats"));
printjson(d.devices.find({ sourceType: "simulated", status: "up" }, { _id: 0, sourceType: 1, status: 1 }).explain("executionStats"));
const scratch = d.getCollection("index_demo");
scratch.createIndex({ category: 1, timestamp: -1 }, { name: "demo_compound_esr" });
printjson(scratch.getIndexes());
scratch.dropIndex("demo_compound_esr");
print("dropped only the temporary demo index");
