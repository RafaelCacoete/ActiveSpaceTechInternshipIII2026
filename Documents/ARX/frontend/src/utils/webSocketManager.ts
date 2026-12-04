import { frameBelongs, MODE, stripMode } from './mode';
import type { WebCommand } from './models/command';
import type { MusicStatus } from './models/music';
import type { Telemetry } from './models/telemetry';
import { currentSimScenario, useMissionControl } from './store';

const RECONNECT_BASE_DELAY = 1000;
const RECONNECT_MAX_DELAY = 30000;
const MAX_RETRIES = 5;

let ws: WebSocket | null = null;
let reconnectAttempts = 0;
let reconnectTimer: ReturnType<typeof setTimeout> | null = null;
let webSocketOn = false;
// The route this page is showing. The backend polls ignition only while the
// page holding control is on /arm or /flight, so it is told on every route change and
// again on every connect.
let currentPage: string | null = null;

function sendPage(socket: WebSocket) {
  if (currentPage === null) return;
  // The route without its prefix, and the mode apart: the backend polls
  // ignition for '/arm' whatever tab it is, and sends live telemetry only
  // to live tabs.
  socket.send(
    JSON.stringify({
      type: 'page',
      data: { path: stripMode(currentPage), mode: MODE },
    })
  );
}

export function reportPage(path: string) {
  currentPage = path;
  if (ws?.readyState === WebSocket.OPEN) sendPage(ws);
}

export function setWebSocket(enabled: boolean) {
  webSocketOn = enabled;

  if (!enabled) {
    closeSocket();
    useMissionControl.setState({ isConnected: false });
    return;
  }

  initWebSocket();
}

/**
 * Closes the current socket and makes sure it cannot come back.
 *
 * The handlers are detached first: a close is asynchronous, and an onclose
 * arriving after the page has asked for a new socket used to schedule a
 * reconnect of its own. Two sockets from one page is not a cosmetic problem --
 * the backend gives each connection its own replay session, so one socket
 * would be watching a recording while the other kept feeding the same store
 * live telemetry, and every panel flickered between the two.
 */
function closeSocket() {
  if (reconnectTimer) {
    clearTimeout(reconnectTimer);
    reconnectTimer = null;
  }

  const old = ws;
  ws = null;

  if (old) {
    old.onopen = null;
    old.onmessage = null;
    old.onclose = null;
    old.onerror = null;
    old.close();
  }
}

export function initWebSocket() {
  if (
    !webSocketOn ||
    ws?.readyState === WebSocket.OPEN ||
    ws?.readyState === WebSocket.CONNECTING
  ) {
    return;
  }

  const host = window.location.host;
  const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:';

  // Every handler below is bound to THIS socket and checks it is still the
  // current one. A superseded socket's events are not this page's business.
  const socket = new WebSocket(`${protocol}//${host}/ws`);
  ws = socket;

  socket.onopen = () => {
    if (ws !== socket) return;

    reconnectAttempts = 0;
    useMissionControl.setState({ isConnected: true });
    sendPage(socket);

    // Control is per connection, so a reconnect arrives watching. If this
    // operator had unlocked, unlock again rather than making them find the
    // password every time the link blips. The password is held in memory
    // only -- never localStorage, where it would outlive the session and the
    // operator.
    useMissionControl.getState().reunlock();

    // A sim tab's pad belongs to its connection: a new connection is a new
    // pad, on the scenario the tab was opened with.
    if (MODE === 'sim') {
      useMissionControl.getState().startSim(currentSimScenario());
    }
  };

  socket.onmessage = (event) => {
    if (ws !== socket) return;

    const msg = JSON.parse(event.data);

    // Telemetry carries no "type"; the server's own messages about control
    // and presence do. Telemetry is the hot path, so it is the default.
    switch (msg.type) {
      case 'control':
        useMissionControl
          .getState()
          .onControl(msg.granted, msg.reason, msg.held);
        return;
      case 'presence':
        useMissionControl.setState({
          viewers: msg.viewers,
          controlHeld: msg.controlHeld,
        });
        return;
      // Mission control's buzzer (the Extras page).
      case 'music':
        useMissionControl.setState({
          music: { ...(msg as MusicStatus), receivedAt: performance.now() },
        });
        return;
      case 'logs':
        useMissionControl.setState({
          availableLogs: msg.logs ?? [],
          starredLogs: msg.starred ?? [],
        });
        return;
      // Something the backend refused, said to whoever asked.
      case 'notice':
        window.alert(msg.text);
        return;
      // The tab's own stream, whichever it is: a replay tab draws only its
      // replay, a sim tab only its simulator, a live tab only the untyped live
      // link. Anything else on the socket is not this tab's business.
      case 'replay':
        if (frameBelongs(MODE, 'replay')) {
          useMissionControl.getState().updateReplay(msg as Telemetry);
        }
        return;
      case 'replay_backfill':
        if (MODE === 'replay') {
          useMissionControl.getState().backfillReplay(msg.at, msg.frames ?? []);
        }
        return;
      default:
        if (frameBelongs(MODE, msg.type)) {
          useMissionControl.getState().updateTelemetry(msg as Telemetry);
        }
    }
  };

  socket.onclose = () => {
    if (ws !== socket) return; // already replaced; nothing to reconnect

    ws = null;
    useMissionControl.setState({ isConnected: false, hasControl: false });

    if (!webSocketOn || reconnectAttempts >= MAX_RETRIES) return;

    const delay = Math.min(
      RECONNECT_BASE_DELAY * 2 ** reconnectAttempts,
      RECONNECT_MAX_DELAY
    );
    reconnectAttempts++;

    reconnectTimer = setTimeout(() => {
      reconnectTimer = null;
      initWebSocket();
    }, delay);
  };

  socket.onerror = () => {
    // This socket, not whatever is current: closing `ws` here used to take
    // down a healthy replacement.
    socket.close();
  };
}

// Vite replaces this module on every edit while the dev server is running, and
// the module-level socket goes with it. Left alone, the old module's socket
// stays open with its handlers still pointing at the same store: an invisible
// second connection, which the backend gives its own replay session, so one
// socket watches a recording while the other feeds the same panels live
// telemetry and everything flickers between the two.
//
// So the module hands over: `accept` keeps the swap local instead of letting
// it cascade into a page reload, `dispose` closes the socket and remembers
// whether it was meant to be open, and the new copy opens a fresh one. Exactly
// one socket, across any number of edits.
if (import.meta.hot) {
  import.meta.hot.accept();

  import.meta.hot.dispose((data: { wasOn?: boolean; page?: string | null }) => {
    data.wasOn = webSocketOn;
    data.page = currentPage;
    webSocketOn = false;
    closeSocket();
  });

  currentPage = import.meta.hot.data?.page ?? null;
  if (import.meta.hot.data?.wasOn) {
    setWebSocket(true);
  }
}

export function sendMessage(message: WebCommand) {
  if (ws && ws.readyState === WebSocket.OPEN) {
    ws.send(JSON.stringify(message));
    return true;
  }

  console.warn('SendMessage failed: WebSocket is not open.');
  return false;
}
