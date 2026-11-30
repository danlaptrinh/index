import { useState } from 'react';
import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom';
import { AuthProvider } from './context/AuthContext';
import { Navbar } from './components/Navbar';
import { DepositDialog } from './components/DepositDialog';
import { StorePage } from './pages/StorePage';
import { OrdersPage } from './pages/OrdersPage';
import { RotatePage } from './pages/RotatePage';
import { IndexerPage } from './pages/IndexerPage';
import { LoginPage } from './pages/LoginPage';
import { RegisterPage } from './pages/RegisterPage';

function AppShell() {
  const [depositOpen, setDepositOpen] = useState(false);
  const [refreshSignal, setRefreshSignal] = useState(0);

  return (
    <div className="min-h-screen bg-slate-50 text-slate-900">
      <Navbar onOpenDeposit={() => setDepositOpen(true)} />
      <Routes>
        <Route path="/" element={<StorePage onOpenDeposit={() => setDepositOpen(true)} />} />
        <Route
          path="/orders"
          element={
            <OrdersPage
              onOpenDeposit={() => setDepositOpen(true)}
              refreshSignal={refreshSignal}
            />
          }
        />
        <Route path="/rotate" element={<RotatePage />} />
        <Route path="/indexer" element={<IndexerPage />} />
        <Route path="/login" element={<LoginPage />} />
        <Route path="/register" element={<RegisterPage />} />
        <Route path="*" element={<Navigate to="/" replace />} />
      </Routes>
      <DepositDialog
        open={depositOpen}
        onClose={() => setDepositOpen(false)}
        onTopupSuccess={() => setRefreshSignal((s) => s + 1)}
      />
    </div>
  );
}

export function App() {
  return (
    <BrowserRouter>
      <AuthProvider>
        <AppShell />
      </AuthProvider>
    </BrowserRouter>
  );
}

export default App;
