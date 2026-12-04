import { useEffect } from 'react';
import {
  CircleMarker,
  MapContainer,
  Popup,
  TileLayer,
  useMap,
} from 'react-leaflet';

import { useTelemetry } from '@/utils/source';

import 'leaflet/dist/leaflet.css';

import styles from './MapsPanel.module.scss';

function MapCenter({
  latitude,
  longitude,
}: {
  latitude: number;
  longitude: number;
}) {
  const map = useMap();

  useEffect(() => {
    const updateMap = () => {
      map.invalidateSize({ pan: false });
      map.setView([latitude, longitude], map.getZoom(), {
        animate: false,
      });
    };

    let frame = requestAnimationFrame(updateMap);
    const observer = new ResizeObserver(() => {
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(updateMap);
    });

    observer.observe(map.getContainer());

    return () => {
      cancelAnimationFrame(frame);
      observer.disconnect();
    };
  }, [latitude, longitude, map]);

  return null;
}

export default function MapsPanel() {
  const gps = useTelemetry((t) => t.status.navigator.gps);

  // satCount is null until the navigator's GPS is talking, and latitude and
  // longitude are null until it has a fix, so a fix has to be positively
  // reported before anything is drawn.
  //
  // There used to be a fallback here that put the map on FEUP with eight
  // invented satellites whenever there was no fix. On a page replaying a
  // flight that is a plausible-looking position for something that never
  // happened there, so it is gone: no fix, no map.
  const hasFix =
    gps.satCount !== null &&
    gps.satCount > 0 &&
    gps.latitude !== null &&
    gps.longitude !== null;

  if (!hasFix) {
    return (
      <section className={styles.panel}>
        <div className={styles.map}>
          <div className={styles.noFix}>
            <span className={styles.noFixTitle}>No GPS fix</span>
            <span className={styles.noFixHint}>
              The navigator's GPS has not reported a position. Indoors it will
              not: it needs sky.
            </span>
          </div>
        </div>

        <div className={styles.coordinates}>
          <span>LAT —</span>
          <span>LON —</span>
          <span>SAT —</span>
        </div>
      </section>
    );
  }

  const latitude = gps.latitude as number;
  const longitude = gps.longitude as number;
  const position: [number, number] = [latitude, longitude];

  return (
    <section className={styles.panel}>
      <div className={styles.map}>
        <MapContainer center={position} zoom={50} scrollWheelZoom>
          {/* Through the backend's tile cache, so the map works with no
              internet once the area has been seen or fetched (make map-tiles). */}
          <TileLayer
            attribution='&copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a>'
            url="/api/tiles/{z}/{x}/{y}.png"
            maxZoom={19}
          />

          <MapCenter latitude={latitude} longitude={longitude} />

          <CircleMarker center={position} radius={8}>
            <Popup>
              {latitude.toFixed(6)}, {longitude.toFixed(6)}
            </Popup>
          </CircleMarker>
        </MapContainer>
      </div>

      <div className={styles.coordinates}>
        <span>LAT {latitude.toFixed(6)}</span>
        <span>LON {longitude.toFixed(6)}</span>
        <span>SAT {gps.satCount}</span>
      </div>
    </section>
  );
}
