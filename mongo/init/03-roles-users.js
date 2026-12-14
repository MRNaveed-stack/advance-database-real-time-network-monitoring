// Run as rmsRoot. Re-running this script updates the configured users and roles safely.
const admin = db.getSiblingDB("admin");
const appDb = db.getSiblingDB("rms");
const required = ["RMS_MONGO_ROOT_USER", "RMS_MONGO_ROOT_PASSWORD", "RMS_MONGO_APP_PASSWORD", "RMS_MONGO_BACKUP_PASSWORD", "RMS_MONGO_READONLY_PASSWORD"];
const missing = required.filter((name) => !process.env[name]);
if (missing.length) throw new Error(`Missing environment variable names: ${missing.join(", ")}`);

function upsertRole(targetDb, role) {
  const current = targetDb.getRole(role.role, { showPrivileges: true });
  const body = { privileges: role.privileges, roles: role.roles };
  if (current) targetDb.updateRole(role.role, body);
  else targetDb.createRole({ role: role.role, ...body });
}
function upsertUser(targetDb, user, password, roles, extra = {}) {
  const present = targetDb.getUser(user);
  if (present) targetDb.updateUser(user, { pwd: password, roles, customData: extra });
  else targetDb.createUser({ user, pwd: password, roles, customData: extra });
}

upsertRole(appDb, {
  role: "rmsApp",
  privileges: [{ resource: { db: "rms", collection: "" }, actions: ["changeStream"] }],
  roles: [{ role: "readWrite", db: "rms" }]
});
upsertRole(admin, {
  role: "rmsBackup",
  privileges: [],
  roles: [{ role: "backup", db: "admin" }]
});
upsertRole(admin, {
  role: "rmsReadOnly",
  privileges: [],
  roles: [{ role: "read", db: "rms" }]
});

upsertUser(appDb, "rmsApp", process.env.RMS_MONGO_APP_PASSWORD, [{ role: "rmsApp", db: "rms" }]);
upsertUser(admin, "rmsBackup", process.env.RMS_MONGO_BACKUP_PASSWORD, [{ role: "rmsBackup", db: "admin" }]);
upsertUser(admin, "rmsReadOnly", process.env.RMS_MONGO_READONLY_PASSWORD, [{ role: "rmsReadOnly", db: "admin" }]);
print("ensured RMS MongoDB roles and users");
