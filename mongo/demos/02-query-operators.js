// All queries in this demo use the isolated rms_demo database.
const d = db.getSiblingDB("rms_demo");
printjson(d.devices.find().pretty().toArray());
printjson(d.devices.findOne({ deviceId: "router-01" }));
printjson(d.devices.find({ sourceType: "simulated" }, { _id: 0, deviceId: 1, status: 1 }).toArray());
printjson(d.devices.find({ "location.coordinates.0": { $lt: -71 } }, { _id: 0, deviceId: 1 }).toArray());
printjson(d.devices.find({ tags: { $elemMatch: { $eq: "production" } } }).toArray());
printjson(d.devices.find({ tags: { $size: 2 } }).toArray());
printjson(d.devices.find({ "tags.0": "core" }).toArray());
printjson(d.incidents.find({ timeline: { $elemMatch: { status: "open", at: { $type: "date" } } } }).toArray());
printjson(d.devices.find({ sourceType: { $eq: "simulated" } }).toArray());
printjson(d.devices.find({ status: { $ne: "up" } }).toArray());
printjson(d.devices.find({ deviceType: { $nin: ["router", "switch"] } }).toArray());
printjson(d.devices.find({ lastSeenAt: { $exists: true, $type: "date" } }).toArray());
printjson(d.devices.find({ tags: { $all: ["linux", "agent"] } }).toArray());
printjson(d.devices.find({ $and: [{ sourceType: "simulated" }, { status: { $in: ["up", "degraded"] } }] }).toArray());
printjson(d.devices.find({ $or: [{ status: "down" }, { status: "unknown" }] }).toArray());
printjson(d.devices.find({ status: { $not: { $eq: "up" } } }).toArray());
printjson(d.devices.find({ $nor: [{ status: "up" }, { status: "degraded" }] }).toArray());
printjson(d.devices.find({ name: { $regex: /^core/i } }).toArray());
printjson(d.logs.find({ $text: { $search: "health failed" } }).toArray());
printjson(d.metrics.find({ "metadata.deviceId": "switch-01", cpuUsage: { $gte: 50, $lt: 90 } }).sort({ timestamp: -1 }).limit(5).toArray());
printjson({ totalDevices: d.devices.countDocuments(), estimatedDevices: d.devices.estimatedDocumentCount(), deviceTypes: d.devices.distinct("deviceType") });

