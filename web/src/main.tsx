import React from "react";
import ReactDOM from "react-dom/client";
import { BrowserRouter, Route, Routes } from "react-router-dom";
import Layout from "./components/Layout";
import OverviewPage from "./pages/OverviewPage";
import RoundsHistoryPage from "./pages/RoundsHistoryPage";
import PredictionsHistoryPage from "./pages/PredictionsHistoryPage";
import TradeExecutionsPage from "./pages/TradeExecutionsPage";
import AnalyzersLabPage from "./pages/AnalyzersLabPage";
import AnalyticsPage from "./pages/AnalyticsPage";
import MistakeReviewsPage from "./pages/MistakeReviewsPage";
import StrategySettingsPage from "./pages/StrategySettingsPage";
import SelfLearningLogPage from "./pages/SelfLearningLogPage";
import "./index.css";

ReactDOM.createRoot(document.getElementById("root")!).render(
  <React.StrictMode>
    <BrowserRouter>
      <Routes>
        <Route path="/" element={<Layout />}>
          <Route index element={<OverviewPage />} />
          <Route path="rounds" element={<RoundsHistoryPage />} />
          <Route path="predictions" element={<PredictionsHistoryPage />} />
          <Route path="trade-executions" element={<TradeExecutionsPage />} />
          <Route path="analyzers" element={<AnalyzersLabPage />} />
          <Route path="analytics" element={<AnalyticsPage />} />
          <Route path="reviews" element={<MistakeReviewsPage />} />
          <Route path="strategy" element={<StrategySettingsPage />} />
          <Route path="self-learning" element={<SelfLearningLogPage />} />
        </Route>
      </Routes>
    </BrowserRouter>
  </React.StrictMode>
);
