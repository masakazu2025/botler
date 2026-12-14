import { Route, Routes } from "react-router-dom";
import { RunScenarioPage } from "./pages/RunScenarioPage";
import { TerminalsPage } from "./pages/TerminalsPage";
import { NavBar } from "./ui";

export function App() {
  return (
    <>
      <NavBar
        items={[
          { to: "/", label: "シナリオを流す" },
          { to: "/terminals", label: "端末" },
        ]}
      />
      <Routes>
        <Route path="/" element={<RunScenarioPage />} />
        <Route path="/terminals" element={<TerminalsPage />} />
      </Routes>
    </>
  );
}
