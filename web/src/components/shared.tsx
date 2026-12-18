import { createContext, useContext, useEffect, useId, useState, type ComponentProps, type ReactNode } from "react"
import { Cable, Check, CheckCircle2, Copy, CircleAlert, Info, Loader2 } from "lucide-react"
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from "@/components/ui/alert-dialog"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Textarea } from "@/components/ui/textarea"
import { toast } from "@/components/toast"
import { cn } from "@/lib/utils"

// formatTime shows server timestamps (RFC 3339) in the browser's time zone.
export function formatTime(value: string) {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  return date.toLocaleString("ko-KR", { month: "long", day: "numeric", weekday: "short", hour: "2-digit", minute: "2-digit", hourCycle: "h23" })
}

export function Logo({ className }: { className?: string }) {
  return (
    <span className={cn("grid size-8 shrink-0 place-items-center rounded-lg border bg-primary text-primary-foreground shadow-sm", className)}>
      <Cable className="size-[55%]" aria-hidden="true" />
    </span>
  )
}

export function Brand({ className }: { className?: string }) {
  return (
    <a href="/" className={cn("inline-flex w-fit items-center gap-2.5 rounded-md font-semibold tracking-tight", className)}>
      <Logo />
      <span className="text-base">DroidPier</span>
    </a>
  )
}

export function initials(name: string) {
  return (name.trim() || "?").slice(0, 1).toUpperCase()
}

export type Tone = "running" | "pending" | "error" | "stopped" | "info"

// statusTone maps the server's Korean status text to a status color.
export function statusTone(status: string): Tone {
  if (status.includes("불가") || /시작 중|생성 중|중지 중|미완료/.test(status)) return "pending"
  if (/실패|오류/.test(status)) return "error"
  if (status.includes("실행 중")) return "running"
  if (status.includes("중지됨")) return "stopped"
  return "info"
}

const toneDot: Record<Tone, string> = {
  running: "bg-emerald-500",
  pending: "bg-amber-500",
  error: "bg-red-500",
  stopped: "bg-zinc-400 dark:bg-zinc-500",
  info: "bg-sky-500",
}

export function StatusDot({ status, tone, className }: { status: string; tone?: Tone; className?: string }) {
  const t = tone ?? statusTone(status)
  return (
    <span className={cn("inline-flex min-w-0 items-center gap-1.5 text-xs font-medium text-muted-foreground", className)}>
      <span className="relative flex size-2 shrink-0">
        {t === "running" && <span className="absolute inset-0 animate-ping rounded-full bg-emerald-500/50" />}
        <span className={cn("relative size-2 rounded-full", toneDot[t])} />
      </span>
      <span className="truncate">{status}</span>
    </span>
  )
}

// PagePanel is the framed page surface: header with actions over a bordered body.
export function PagePanel({ icon, title, description, actions, children, className }: {
  icon?: ReactNode
  title: ReactNode
  description?: ReactNode
  actions?: ReactNode
  children?: ReactNode
  className?: string
}) {
  return (
    <section className="min-w-0 rounded-xl border bg-sidebar p-1 sm:p-1.5">
      <div className="rounded-lg bg-background shadow-sm ring-1 ring-border/40 dark:ring-0">
        <div className="flex flex-wrap items-start justify-between gap-x-4 gap-y-3 p-4 sm:p-6">
          <div className="min-w-0 flex-1">
            <h1 className="flex items-center gap-2 text-xl font-semibold tracking-tight">
              {icon && <span className="text-muted-foreground [&>svg]:size-5">{icon}</span>}
              {title}
            </h1>
            {description && <p className="mt-1 text-sm text-muted-foreground">{description}</p>}
          </div>
          {actions && <div className="flex flex-wrap items-center gap-2">{actions}</div>}
        </div>
        {children && <div className={cn("grid grid-cols-1 gap-4 border-t px-3 py-4 sm:px-6 sm:py-6", className)}>{children}</div>}
      </div>
    </section>
  )
}

const PendingContext = createContext(false)

type PostFormProps = {
  action: string
  csrf?: string
  hidden?: Record<string, string>
  className?: string
  id?: string
  children: ReactNode
}

export function PostForm({ action, csrf, hidden, className, id, children }: PostFormProps) {
  const [pending, setPending] = useState(false)
  useEffect(() => {
    const reset = () => setPending(false)
    window.addEventListener("pageshow", reset)
    return () => window.removeEventListener("pageshow", reset)
  }, [])
  return (
    <PendingContext value={pending}>
      <form id={id} action={action} method="post" className={className} onSubmit={() => setPending(true)}>
        {csrf !== undefined && <input type="hidden" name="csrf" value={csrf} />}
        {Object.entries(hidden ?? {}).map(([name, value]) => (
          <input key={name} type="hidden" name={name} value={value} />
        ))}
        {children}
      </form>
    </PendingContext>
  )
}

export function SubmitButton({ children, disabled, ...props }: Omit<ComponentProps<typeof Button>, "type">) {
  const pending = useContext(PendingContext)
  return (
    <Button type="submit" disabled={pending || disabled} {...props}>
      {pending && <Loader2 className="animate-spin" aria-hidden="true" />}
      {children}
    </Button>
  )
}

export function ConfirmSubmit({ formId, title, description, confirmLabel, destructive, trigger, open, onOpenChange }: {
  formId: string
  title: string
  description: string
  confirmLabel: string
  destructive?: boolean
  trigger?: ReactNode
  open?: boolean
  onOpenChange?: (open: boolean) => void
}) {
  return (
    <AlertDialog open={open} onOpenChange={onOpenChange}>
      {trigger && <AlertDialogTrigger asChild>{trigger}</AlertDialogTrigger>}
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{title}</AlertDialogTitle>
          <AlertDialogDescription>{description}</AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>취소</AlertDialogCancel>
          <AlertDialogAction
            variant={destructive ? "destructive" : "default"}
            onClick={() => (document.getElementById(formId) as HTMLFormElement | null)?.requestSubmit()}
          >
            {confirmLabel}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}

type InputFieldProps = ComponentProps<typeof Input> & {
  label: string
  hint?: string
}

export function InputField({ label, hint, id, ...props }: InputFieldProps) {
  const uid = useId()
  const fieldId = id ?? uid
  const hintId = hint ? `${fieldId}-hint` : undefined
  return (
    <div className="grid min-w-0 content-start gap-2">
      <Label htmlFor={fieldId}>{label}</Label>
      <Input id={fieldId} aria-describedby={hintId} {...props} />
      {hint && <p id={hintId} className="text-xs leading-relaxed text-muted-foreground">{hint}</p>}
    </div>
  )
}

export function PublicKeyField({ optional = false }: { optional?: boolean }) {
  const id = useId()
  return (
    <div className="grid gap-2">
      <Label htmlFor={id}>ADB 공개 키 {optional && <span className="font-normal text-muted-foreground">선택</span>}</Label>
      <Textarea
        id={id}
        name="adb_key"
        rows={3}
        autoComplete="off"
        spellCheck={false}
        aria-describedby={`${id}-hint`}
        className="resize-y font-mono text-sm"
        placeholder="adbkey.pub 파일의 내용을 붙여넣으세요"
      />
      <p id={`${id}-hint`} className="text-xs leading-relaxed text-muted-foreground">
        {optional ? "나중에 내 계정에서 등록할 수도 있습니다." : "공개 키만 입력하세요. 비워서 저장하면 등록된 키가 삭제됩니다."}
      </p>
    </div>
  )
}

export function Message({
  kind,
  title,
  children,
  action,
}: {
  kind: "info" | "success" | "error"
  title?: string
  children: ReactNode
  action?: ReactNode
}) {
  const Icon = { info: Info, success: CheckCircle2, error: CircleAlert }[kind]
  return (
    <Alert variant={kind === "error" ? "destructive" : "default"} role={kind === "error" ? "alert" : "status"}>
      <Icon aria-hidden="true" />
      {title && <AlertTitle>{title}</AlertTitle>}
      <AlertDescription className="break-words">
        {children}
        {action && <div className="mt-2">{action}</div>}
      </AlertDescription>
    </Alert>
  )
}

export function CopyLine({ label, text }: { label?: string; text: string }) {
  const [copied, setCopied] = useState(false)
  useEffect(() => {
    if (!copied) return
    const timer = window.setTimeout(() => setCopied(false), 1500)
    return () => window.clearTimeout(timer)
  }, [copied])
  return (
    <div className="grid gap-1.5">
      {label && <p className="text-xs font-medium text-muted-foreground">{label}</p>}
      <div className="flex items-start gap-2 rounded-md border bg-muted/60 py-1.5 pr-1.5 pl-3 dark:bg-zinc-950">
        <code className="min-w-0 flex-1 py-1 font-mono text-xs leading-relaxed wrap-anywhere">{text}</code>
        <Button
          type="button"
          variant="ghost"
          size="icon"
          className="size-7 shrink-0"
          aria-label={copied ? "복사됨" : "복사"}
          onClick={() => {
            void navigator.clipboard?.writeText(text).then(() => {
              setCopied(true)
              toast("복사했습니다.")
            }, () => toast("복사하지 못했습니다. 직접 선택해 복사하세요.", "error"))
          }}
        >
          {copied ? <Check aria-hidden="true" /> : <Copy aria-hidden="true" />}
        </Button>
      </div>
    </div>
  )
}



export function EmptyState({ icon, title, children }: { icon: ReactNode; title: string; children?: ReactNode }) {
  return (
    <div className="grid min-h-64 place-content-center justify-items-center gap-2 rounded-lg border border-dashed px-6 py-12 text-center">
      <span className="grid size-12 place-items-center rounded-full border bg-muted/50 text-muted-foreground [&>svg]:size-5">{icon}</span>
      <h2 className="mt-2 text-sm font-semibold">{title}</h2>
      <div className="grid max-w-sm justify-items-center gap-4 text-sm text-muted-foreground">{children}</div>
    </div>
  )
}
