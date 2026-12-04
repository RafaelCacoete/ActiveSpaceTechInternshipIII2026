import { useEffect } from 'react';
import {
  BrowserRouter,
  Navigate,
  Route,
  Routes,
  useLocation,
} from 'react-router-dom';

import Coach from '@/components/Coach';
import ArmFirePage from '@/pages/console/ArmFirePage';
import ConfigPage from '@/pages/console/ConfigPage';
import FillConsolePage from '@/pages/console/FillConsolePage';
import FlightPage from '@/pages/console/FlightPage';
import HydroTestPage from '@/pages/console/HydroTestPage';
import PracticePage from '@/pages/console/PracticePage';
import PreflightPage from '@/pages/console/PreflightPage';
import RecoveryPage from '@/pages/console/RecoveryPage';
import ReportPage from '@/pages/console/ReportPage';
import ReviewPage from '@/pages/console/ReviewPage';
import SensorsPage from '@/pages/console/SensorsPage';
import { useAppliedTheme } from '@/pages/console/Shell';
import SplashPage from '@/pages/console/SplashPage';
import StartPage from '@/pages/console/StartPage';
import TrainingPage from '@/pages/console/TrainingPage';
import { BASE, MODE } from '@/utils/mode';
import { reportPage, setWebSocket } from '@/utils/webSocketManager';

function WebSocketInitializer() {
  // Open for the life of the app, the start screen included: it says whether
  // the backend and the board are there. It used to be torn down and rebuilt on
  // every route change, which also meant the link dropped each time someone
  // changed page.
  useEffect(() => {
    setWebSocket(true);

    return () => setWebSocket(false);
  }, []);

  return null;
}

// Tells the backend which page this is: it polls ignition only while the page
// holding control is on Arm & Fire or Flight.
function PageReporter() {
  const { pathname } = useLocation();

  useEffect(() => {
    reportPage(pathname);
  }, [pathname]);

  return null;
}

function Theme() {
  useAppliedTheme();
  // The tab's world colours it (tokens.scss): live blue, sim violet, replay amber.
  useEffect(() => {
    document.documentElement.dataset.mode = MODE;
  }, []);
  return null;
}

export default function App() {
  return (
    <BrowserRouter>
      <WebSocketInitializer />
      <PageReporter />
      <Theme />

      {/* The same pages in every mode, under the tab's prefix (utils/mode). A
          replay tab has no start screen of its own: it lands on Fill. */}
      {MODE === 'sim' && <Coach />}

      <Routes>
        <Route path={BASE || '/'}>
          <Route
            index
            element={
              MODE === 'replay' ? (
                <Navigate to="fill" replace />
              ) : (
                <SplashPage />
              )
            }
          />
          <Route path="start" element={<StartPage />} />
          <Route path="preflight" element={<PreflightPage />} />
          <Route path="fill" element={<FillConsolePage />} />
          <Route path="arm" element={<ArmFirePage />} />
          <Route path="flight" element={<FlightPage />} />
          <Route path="recovery" element={<RecoveryPage />} />
          <Route path="test" element={<HydroTestPage />} />
          <Route path="sensors" element={<SensorsPage />} />
          <Route path="config" element={<ConfigPage />} />
          <Route path="review" element={<ReviewPage />} />
          <Route path="train" element={<TrainingPage />} />
          <Route path="practice" element={<PracticePage />} />
          <Route path="train/report" element={<ReportPage />} />
          {/* An old bookmark (/filling, /launch, /v2/...) lands on the start. */}
          <Route path="*" element={<Navigate to={BASE || '/'} replace />} />
        </Route>
      </Routes>
    </BrowserRouter>
  );
}
