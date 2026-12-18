import { useSyncExternalStore } from "react"
import { CheckCircle2, CircleAlert, Info, X } from "lucide-react"
import { cn } from "@/lib/utils"

type Kind = "success" | "error" | "info"
type Item = { id: number; kind: Kind; message: string }

let items: Item[] = []
let next = 0
const listeners = new Set<() => void>()

function emit() {
  listeners.forEach((listener) => listener())
}

function dismiss(id: number) {
  items = items.filter((item) => item.id !== id)
  emit()
}

// toast shows a short message; errors stay longer.
export function toast(message: string, kind: Kind = "success") {
  const id = ++next
  items = [...items.slice(-3), { id, kind, message }]
  emit()
  window.setTimeout(() => dismiss(id), kind === "error" ? 9000 : 3500)
}

const icons = { success: CheckCircle2, error: CircleAlert, info: Info }

export function Toaster() {
  const current = useSyncExternalStore(
    (listener) => {
      listeners.add(listener)
      return () => listeners.delete(listener)
    },
    () => items,
  )
  return (
    <div className="pointer-events-none fixed inset-x-4 bottom-4 z-[100] grid justify-items-center gap-2 sm:inset-x-auto sm:right-4 sm:justify-items-end" aria-live="polite">
      {current.map((item) => {
        const Icon = icons[item.kind]
        return (
          <div
            key={item.id}
            role={item.kind === "error" ? "alert" : "status"}
            className="pointer-events-auto flex w-full max-w-sm items-start gap-3 rounded-lg border bg-popover p-3 pr-2 text-sm text-popover-foreground shadow-lg animate-in fade-in slide-in-from-bottom-2"
          >
            <Icon className={cn("mt-0.5 size-4 shrink-0", item.kind === "success" && "text-emerald-500", item.kind === "error" && "text-destructive", item.kind === "info" && "text-sky-500")} aria-hidden="true" />
            <p className="min-w-0 flex-1 leading-relaxed break-words">{item.message}</p>
            <button type="button" className="rounded-sm p-0.5 text-muted-foreground hover:text-foreground" onClick={() => dismiss(item.id)} aria-label="알림 닫기">
              <X className="size-4" aria-hidden="true" />
            </button>
          </div>
        )
      })}
    </div>
  )
}
