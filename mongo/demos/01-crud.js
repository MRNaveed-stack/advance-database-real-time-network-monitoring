// CRUD operators are demonstrated only in the isolated demo database.
const d = db.getSiblingDB("rms_demo");
const c = d.getCollection("crud_demo");
c.deleteMany({});
c.insertOne({ _id: "crud-1", name: "alpha", count: 1, tags: ["a"], status: "new", schemaVersion: 1 });
c.insertMany([
  { _id: "crud-2", name: "beta", count: 2, tags: ["b"], status: "new", schemaVersion: 1 },
  { _id: "crud-3", name: "gamma", count: 3, tags: ["a", "c"], status: "new", schemaVersion: 1 }
]);
printjson(c.find().pretty().toArray());
printjson(c.findOne({ _id: "crud-1" }));
c.updateOne({ _id: "crud-1" }, { $set: { status: "active" }, $inc: { count: 1 }, $push: { tags: "b" }, $currentDate: { updatedAt: true } });
c.updateOne({ _id: "crud-1" }, { $addToSet: { tags: "c" } });
c.updateMany({ status: "new" }, { $set: { status: "queued" } });
c.updateOne({ _id: "crud-1" }, { $unset: { obsolete: "" }, $pull: { tags: "a" }, $rename: { name: "displayName" } });
c.updateOne({ _id: "crud-1" }, { $pop: { tags: 1 } });
c.replaceOne({ _id: "crud-2" }, { _id: "crud-2", displayName: "beta replacement", count: 2, tags: ["b"], status: "replaced", schemaVersion: 1 });
c.updateOne({ _id: "crud-upsert" }, { $set: { displayName: "upserted", schemaVersion: 1 } }, { upsert: true });
c.bulkWrite([
  { updateOne: { filter: { _id: "crud-3" }, update: { $inc: { count: 10 } } } },
  { insertOne: { document: { _id: "crud-4", displayName: "bulk insert", count: 4, tags: [], status: "new", schemaVersion: 1 } } }
]);
printjson(c.find().sort({ count: -1, _id: 1 }).skip(0).limit(10).toArray());
c.deleteOne({ _id: "crud-4" });
c.deleteMany({ status: "queued" });
printjson({ remaining: c.countDocuments(), estimated: c.estimatedDocumentCount() });
