import { createRoot } from "react-dom/client"
import { Dashboard } from "@/components/dashboard"
import { Login } from "@/components/login"
import { TokenScreen } from "@/components/token"
import type { DashboardPage, TokenPage } from "@/page"
import "./index.css"

if (import.meta.env.VITE_REACT_GRAB) {
  void import("react-grab")
}

const container = document.getElementById("app")
if (container?.dataset.view) {
  if (container.dataset.nonce) {
    ;(globalThis as { __webpack_nonce__?: string }).__webpack_nonce__ = container.dataset.nonce
  }
  const view = JSON.parse(container.dataset.view)
  const root = createRoot(container)
  if (container.dataset.screen === "login") {
    const login = view as { Error: string; Notice: string }
    root.render(<Login error={login.Error} notice={login.Notice} />)
  } else if (container.dataset.screen === "token") {
    root.render(<TokenScreen page={view as TokenPage} />)
  } else {
    root.render(<Dashboard page={view as DashboardPage} />)
  }
}
