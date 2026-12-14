// Show namespace, creation, capped status, validators, and collection listing in rms_demo.
const d = db.getSiblingDB("rms_demo");
if (!d.getCollectionNames().includes("collection_demo")) {
  d.createCollection("collection_demo", { validator: { $jsonSchema: { bsonType: "object", required: ["name", "schemaVersion"], properties: { name: { bsonType: "string" }, schemaVersion: { bsonType: "int" } } } }, validationLevel: "moderate", validationAction: "error" });
}
if (!d.getCollectionNames().includes("live_feed_demo")) d.createCollection("live_feed_demo", { capped: true, size: 1024 * 1024, max: 1000 });
printjson({ current: d.getName(), collections: d.getCollectionNames(), liveFeedStats: d.live_feed_demo.stats() });
printjson(d.runCommand({ listCollections: 1, filter: { name: "collection_demo" } }));
// Never drop databases or collections from this demo; the explicit reset is 08-reset-demo.js.
