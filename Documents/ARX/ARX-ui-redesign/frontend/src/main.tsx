import { createRoot } from 'react-dom/client';

import '@fontsource/geist-sans/300.css';
import '@fontsource/geist-sans/400.css';
import '@fontsource/geist-sans/500.css';
import '@fontsource/geist-sans/600.css';
// Frutiger Aero's face (tokens.scss).
import '@fontsource/open-sans/400.css';
import '@fontsource/open-sans/600.css';
// The splash's face, as before the console (Alex, 2026-11-09).
import '@fontsource/space-mono/400.css';
import '@fontsource/space-mono/700.css';
// The CRT theme's text and numerals (tokens.scss).
import '@fontsource/share-tech-mono/400.css';
import '@fontsource/vt323/400.css';

import './styles/global.scss';
import './pages/console/tokens.scss';

import App from './App.tsx';

// React's development build adds a performance.measure entry per component
// render for its timeline, and nothing ever clears them: on /filling that was
// ~360 a second, 1.3 million an hour, and the tab froze at 8 GB (2026-10-05).
// ARX reads no measures, so the dev server drops them; the prod build makes none.
if (import.meta.env.DEV) {
  setInterval(() => performance.clearMeasures(), 5000);
}

const rootElement = document.getElementById('root');
if (!rootElement) throw new Error('Root element not found');

createRoot(rootElement).render(<App />);
