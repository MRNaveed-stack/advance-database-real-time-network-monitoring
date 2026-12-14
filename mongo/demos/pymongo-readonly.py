"""Read-only PyMongo example. Provide RMS_MONGODB_URI from SSM in the remote shell."""
import os
from pymongo import MongoClient

uri = os.environ.get("RMS_MONGODB_URI")
if not uri:
    raise RuntimeError("Missing environment variable: RMS_MONGODB_URI")
with MongoClient(uri, appname="rms-course-demo", serverSelectionTimeoutMS=5000) as client:
    rows = list(client.rms.devices.find({}, {"_id": 0, "deviceId": 1, "status": 1}).limit(10))
    print(rows)
