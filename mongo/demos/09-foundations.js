// Read-only shell and BSON examples; run with an admin-capable account in a trusted session.
const d = db.getSiblingDB("rms_demo");
printjson({ currentDatabase: db.getName(), demoDatabase: d.getName() });
printjson(db.adminCommand({ listDatabases: 1, nameOnly: true }));
printjson({ objectId: ObjectId(), timestamp: new Date(), decimal128: NumberDecimal("12.50"), binaryType: BinData(0, "AQID") });
printjson({ regularCollection: d.devices.getName(), timeseriesOptions: d.getCollectionInfos({ name: "metrics" })[0].options });
