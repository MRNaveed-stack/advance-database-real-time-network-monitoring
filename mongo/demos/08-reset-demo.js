// Local development destructive action is limited to the named demo database.
if (db.getName() !== "rms_demo") throw new Error("Refusing to drop any database except rms_demo");
const consent = process.env.RMS_ALLOW_DEMO_RESET;
if (consent !== "1") throw new Error("Set RMS_ALLOW_DEMO_RESET=1 in the shell session to reset rms_demo");
db.dropDatabase();
print("dropped rms_demo; production database rms was not touched");
