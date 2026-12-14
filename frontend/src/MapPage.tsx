import { useEffect, useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { CircleMarker, MapContainer, Popup, TileLayer, useMap, ZoomControl } from "react-leaflet";
import { api, type Device } from "./api/client";
import { useAuth } from "./auth";

function statusColor(status?: string) {
  return status === "up" ? "#38b879" : status === "degraded" ? "#e8ad43" : status === "down" ? "#ea5f68" : "#72809a";
}

type LocatedDevice = Device & { location: NonNullable<Device["location"]> };

function hasValidLocation(device: Device): device is LocatedDevice {
  const coordinates = device.location?.coordinates;
  if (!coordinates || coordinates.length !== 2) return false;
  const [longitude, latitude] = coordinates;
  return Number.isFinite(longitude) && longitude >= -180 && longitude <= 180 &&
    Number.isFinite(latitude) && latitude >= -90 && latitude <= 90;
}

function FitSavedLocations({ points }: { points: [number, number][] }) {
  const map = useMap();

  useEffect(() => {
    if (points.length === 0) {
      map.setView([0, 0], 2);
    } else if (points.length === 1) {
      map.setView(points[0], 12);
    } else {
      map.fitBounds(points, { padding: [36, 36], maxZoom: 12 });
    }
  }, [map, points]);

  return null;
}

export default function MapPage() {
  const client = useQueryClient();
  const { user } = useAuth();
  const canEdit = user?.role === "admin" || user?.role === "operator";
  const devices = useQuery({ queryKey: ["devices", 0], queryFn: () => api.devices() });
  const [mode, setMode] = useState<"all" | "near">("all");
  const [selected, setSelected] = useState("");
  const [latitude, setLatitude] = useState("");
  const [longitude, setLongitude] = useState("");
  const [locationLabel, setLocationLabel] = useState("");
  const [searchLatitude, setSearchLatitude] = useState("");
  const [searchLongitude, setSearchLongitude] = useState("");
  const [radius, setRadius] = useState("20000");
  const [geoError, setGeoError] = useState("");
  const [geoBusy, setGeoBusy] = useState(false);

  const nearCoordinatesAreValid = Number.isFinite(Number(searchLatitude)) && searchLatitude !== "" &&
    Number(searchLatitude) >= -90 && Number(searchLatitude) <= 90 &&
    Number.isFinite(Number(searchLongitude)) && searchLongitude !== "" &&
    Number(searchLongitude) >= -180 && Number(searchLongitude) <= 180 &&
    Number(radius) > 0 && Number(radius) <= 200000;
  const locationQuery = useQuery({
    queryKey: ["geo-devices", "near", searchLongitude, searchLatitude, radius],
    enabled: mode === "near" && nearCoordinatesAreValid,
    queryFn: () => api.geoNearDevices(Number(searchLongitude), Number(searchLatitude), Number(radius)),
  });

  const located = useMemo(() => {
    const candidates = mode === "near" ? locationQuery.data?.items ?? [] : devices.data?.items ?? [];
    return candidates.filter(hasValidLocation);
  }, [devices.data?.items, locationQuery.data?.items, mode]);
  const points = useMemo<[number, number][]>(() => located.map((device) => [
    device.location.coordinates[1], device.location.coordinates[0],
  ]), [located]);
  const locationUpdate = useMutation({
    mutationFn: ({ deviceId, lat, lon, label }: { deviceId: string; lat: number; lon: number; label: string }) =>
      api.updateDevice(deviceId, {
        location: { type: "Point", coordinates: [lon, lat] },
        locationLabel: label.trim(),
      }),
    onSuccess: async () => {
      await client.invalidateQueries({ queryKey: ["geo-devices"] });
      await client.invalidateQueries({ queryKey: ["devices"] });
    },
  });

  const selectDevice = (deviceId: string) => {
    setSelected(deviceId);
    const device = devices.data?.items.find((item) => item.deviceId === deviceId);
    setLatitude(device?.location ? String(device.location.coordinates[1]) : "");
    setLongitude(device?.location ? String(device.location.coordinates[0]) : "");
    setLocationLabel(device?.locationLabel ?? "");
    setGeoError("");
  };

  const captureWindowsLocation = () => {
    setGeoError("");
    if (!window.isSecureContext) {
      setGeoError("Browser location needs a secure page. On this PC, open the dashboard at http://127.0.0.1:5173.");
      return;
    }
    if (!navigator.geolocation) {
      setGeoError("This browser does not provide location access. You can enter coordinates manually.");
      return;
    }

    setGeoBusy(true);
    navigator.geolocation.getCurrentPosition((position) => {
      const device = devices.data?.items.find((item) => item.deviceId === "windows-01");
      if (!device) {
        setGeoError("windows-01 is not registered yet.");
        setGeoBusy(false);
        return;
      }
      setSelected(device.deviceId);
      setLatitude(String(position.coords.latitude));
      setLongitude(String(position.coords.longitude));
      setLocationLabel(device.locationLabel ?? "");
      setGeoBusy(false);
    }, (error) => {
      const messages: Record<number, string> = {
        1: "Location permission was denied. Allow it in the browser settings, or enter coordinates manually.",
        2: "Windows could not determine a position. Check Windows location settings, or enter coordinates manually.",
        3: "The location request timed out. Try again or enter coordinates manually.",
      };
      setGeoError(messages[error.code] ?? "Could not read this PC's location. Enter coordinates manually.");
      setGeoBusy(false);
    }, { enableHighAccuracy: false, maximumAge: 30000, timeout: 20000 });
  };

  const saveLocation = () => {
    const lat = Number(latitude);
    const lon = Number(longitude);
    if (!selected || latitude === "" || longitude === "" || !Number.isFinite(lat) || !Number.isFinite(lon) ||
        lat < -90 || lat > 90 || lon < -180 || lon > 180) {
      setGeoError("Choose a device and enter a valid latitude (−90 to 90) and longitude (−180 to 180).");
      return;
    }
    setGeoError("");
    locationUpdate.mutate({ deviceId: selected, lat, lon, label: locationLabel });
  };

  const refresh = () => {
    void devices.refetch();
    if (mode === "near" && nearCoordinatesAreValid) void locationQuery.refetch();
  };
  const isLoading = devices.isPending || (mode === "near" && locationQuery.isFetching);
  const queryError = mode === "near" ? locationQuery.error : devices.error;

  return <>
    <div className="page-heading">
      <div><p className="eyebrow">GEOLOCATION</p><h1>Device map</h1><p className="page-subtitle">Saved physical locations and device status on an interactive street map.</p></div>
      <div className="heading-actions"><button className="button button-secondary" onClick={refresh}>↻ Refresh</button></div>
    </div>
    <div className="map-meta">
      <span><strong>{located.length}</strong> devices in this view</span>
      <span className="map-legend"><i className="legend-dot legend-green" />Up <i className="legend-dot legend-amber" />Degraded <i className="legend-dot legend-red" />Down</span>
    </div>
    <div className="filter-toolbar map-controls">
      <label>View <select value={mode} onChange={(event) => setMode(event.target.value as "all" | "near")}><option value="all">All saved locations</option><option value="near">Near coordinates</option></select></label>
      {mode === "near" && <>
        <label>Search latitude <input aria-label="Search latitude" type="number" min="-90" max="90" step="any" value={searchLatitude} onChange={(event) => setSearchLatitude(event.target.value)} /></label>
        <label>Search longitude <input aria-label="Search longitude" type="number" min="-180" max="180" step="any" value={searchLongitude} onChange={(event) => setSearchLongitude(event.target.value)} /></label>
        <label>Radius in meters <input aria-label="Search radius in meters" type="number" min="1" max="200000" value={radius} onChange={(event) => setRadius(event.target.value)} /></label>
      </>}
      <label>Device location <select aria-label="Device to locate" value={selected} onChange={(event) => selectDevice(event.target.value)}><option value="">Select device</option>{devices.data?.items.map((device) => <option key={device.deviceId} value={device.deviceId}>{device.name} ({device.deviceId})</option>)}</select></label>
      {devices.data?.items.some((device) => device.deviceId === "windows-01") && canEdit && <button className="button button-secondary" onClick={captureWindowsLocation} disabled={geoBusy || locationUpdate.isPending}>{geoBusy ? "Finding this PC…" : "Use this PC’s browser location"}</button>}
    </div>

    {canEdit && <section className="panel map-location-editor">
      <div className="panel-heading"><div><h2>Set a device location</h2><p>Windows: use browser location above. Ubuntu and other devices: enter coordinates manually.</p></div></div>
      <div className="filter-toolbar map-controls">
        <label>Latitude <input aria-label="Location latitude" type="number" min="-90" max="90" step="any" value={latitude} onChange={(event) => setLatitude(event.target.value)} /></label>
        <label>Longitude <input aria-label="Location longitude" type="number" min="-180" max="180" step="any" value={longitude} onChange={(event) => setLongitude(event.target.value)} /></label>
        <label>Place label or address <input aria-label="Place label or address" type="text" maxLength={200} placeholder="For example: Home lab, Lahore" value={locationLabel} onChange={(event) => setLocationLabel(event.target.value)} /></label>
        <button className="button button-primary" onClick={saveLocation} disabled={!selected || locationUpdate.isPending || devices.isPending}>{locationUpdate.isPending ? "Saving…" : "Save location"}</button>
      </div>
      <p className="muted map-privacy-note">Browser location provides coordinates only; it may require Windows location permission. Add an address or label yourself. Coordinates and labels are sent only to this local RMS API.</p>
      {geoError && <p className="form-error" role="alert">{geoError}</p>}
      {locationUpdate.isSuccess && <p className="success-message" role="status">Location saved for {locationUpdate.data.name}.</p>}
      {locationUpdate.error && <p className="form-error" role="alert">Could not save location: {locationUpdate.error.message}</p>}
    </section>}

    {queryError && <div className="state-panel state-error"><strong>Could not load device locations</strong><span>{queryError.message}</span><button className="button button-secondary" onClick={refresh}>Try again</button></div>}
    {mode === "near" && !nearCoordinatesAreValid && <div className="panel-empty-small">Enter a valid latitude and longitude to search nearby saved points.</div>}
    <section className="map-panel">
      <MapContainer center={[0, 0]} zoom={2} zoomControl={false} scrollWheelZoom className="leaflet-map">
        <ZoomControl position="bottomright" />
        <TileLayer
          attribution='&copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a> contributors'
          url="https://tile.openstreetmap.org/{z}/{x}/{y}.png"
          maxZoom={19}
        />
        <FitSavedLocations points={points} />
        {located.map((device) => (
          <CircleMarker key={device.deviceId} center={[device.location.coordinates[1], device.location.coordinates[0]]} radius={8} pathOptions={{ color: statusColor(device.status), fillColor: statusColor(device.status), fillOpacity: .86 }}>
            <Popup><strong>{device.name}</strong><br />{device.deviceId}<br />Status: {device.status ?? "unknown"}<br />{device.locationLabel && <>Place: {device.locationLabel}<br /></>}{device.location.coordinates[1]}, {device.location.coordinates[0]}</Popup>
          </CircleMarker>
        ))}
      </MapContainer>
      {!isLoading && located.length === 0 && <div className="map-empty-callout"><div className="map-pin-empty">⌖</div><strong>{mode === "near" ? "No saved points in this radius" : "No saved locations yet"}</strong><span>Save coordinates for a device to show it on the map.</span></div>}
    </section>
  </>;
}
