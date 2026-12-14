// GeoJSON queries and recursive dependency traversal; uses only rms_demo.
const d = db.getSiblingDB("rms_demo");
printjson(d.devices.find({ location: { $near: { $geometry: { type: "Point", coordinates: [-71.0590, 42.3600] }, $maxDistance: 2000 } } }, { _id: 0, deviceId: 1, name: 1 }).toArray());
printjson(d.devices.aggregate([
  { $geoNear: { near: { type: "Point", coordinates: [-71.0590, 42.3600] }, distanceField: "distanceMeters", spherical: true, maxDistance: 2000 } },
  { $project: { _id: 0, deviceId: 1, distanceMeters: 1 } },
  { $sort: { distanceMeters: 1 } }
]).toArray());
printjson(d.devices.find({ location: { $geoWithin: { $geometry: { type: "Polygon", coordinates: [[[-72, 42], [-70, 42], [-70, 43], [-72, 43], [-72, 42]]] } } } }, { _id: 0, deviceId: 1, name: 1 }).toArray());
printjson(d.device_links.aggregate([
  { $match: { from: "router-01" } },
  { $graphLookup: { from: "device_links", startWith: "$to", connectFromField: "to", connectToField: "from", as: "blastRadius", maxDepth: 8, depthField: "depth" } },
  { $project: { _id: 0, from: 1, to: 1, blastRadius: 1 } }
]).toArray());
