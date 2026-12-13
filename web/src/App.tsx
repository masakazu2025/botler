import { Route, Routes } from "react-router-dom";
import { RunScenarioPage } from "./pages/RunScenarioPage";

export function App() {
  return (
    <Routes>
      <Route path="/" element={<RunScenarioPage />} />
    </Routes>
  );
}
