// Run once against a fresh mongod through localhost exception, then authenticate as rmsRoot.
const admin = db.getSiblingDB("admin");
const rootUser = process.env.RMS_MONGO_ROOT_USER || "rmsRoot";
const rootPassword = process.env.RMS_MONGO_ROOT_PASSWORD;
if (!rootPassword) throw new Error("Missing environment variable: RMS_MONGO_ROOT_PASSWORD");
const users = admin.getUsers().users;
if (!users.some((user) => user.user === rootUser)) {
  admin.createUser({ user: rootUser, pwd: rootPassword, roles: [{ role: "root", db: "admin" }] });
  print("created initial MongoDB root account");
} else {
  print("MongoDB root account already exists");
}
