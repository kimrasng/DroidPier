import { createContext, useContext, useEffect, useId, useState, type ComponentProps, type ReactNode } from "react"
import { Cable, Check, CheckCircle2, Copy, ChevronDown, CircleAlert, Info, Loader2 } from "lucide-react"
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
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/components/ui/collapsible"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Textarea } from "@/components/ui/textarea"

export function Brand() {
  return (
    <a href="/" className="inline-flex w-fit items-center gap-2 rounded-md font-semibold tracking-tight">
      <span className="grid size-8 place-items-center rounded-lg bg-primary text-primary-foreground">
        <Cable className="size-4" aria-hidden="true" />
      </span>
      <span className="text-base">DroidPier</span>
    </a>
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
            className={destructive ? "bg-destructive text-white hover:bg-destructive/90" : undefined}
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
    <div className="grid min-w-0 gap-2">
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
      <div className="flex items-start gap-2 rounded-md border bg-muted/50 py-1.5 pr-1.5 pl-3">
        <code className="min-w-0 flex-1 py-1 font-mono text-xs leading-relaxed wrap-anywhere">{text}</code>
        <Button
          type="button"
          variant="ghost"
          size="icon"
          className="size-7 shrink-0"
          aria-label={copied ? "복사됨" : "명령어 복사"}
          onClick={() => {
            void navigator.clipboard?.writeText(text).then(() => setCopied(true), () => undefined)
          }}
        >
          {copied ? <Check aria-hidden="true" /> : <Copy aria-hidden="true" />}
        </Button>
      </div>
    </div>
  )
}

export function Disclosure({ title, defaultOpen, children }: { title: string; defaultOpen?: boolean; children: ReactNode }) {
  return (
    <Collapsible defaultOpen={defaultOpen} className="group/disclosure grid gap-3">
      <CollapsibleTrigger asChild>
        <Button variant="ghost" size="sm" className="w-full justify-between px-2">
          {title}
          <ChevronDown className="transition-transform group-data-[state=open]/disclosure:rotate-180" aria-hidden="true" />
        </Button>
      </CollapsibleTrigger>
      <CollapsibleContent className="grid gap-3 px-2">{children}</CollapsibleContent>
    </Collapsible>
  )
}

export function PageHeader({ title, description, action }: { title: string; description: string; action?: ReactNode }) {
  return (
    <div className="flex flex-wrap items-start justify-between gap-3">
      <div className="min-w-0">
        <h1 className="text-2xl font-semibold tracking-tight">{title}</h1>
        <p className="mt-1 text-sm text-muted-foreground">{description}</p>
      </div>
      {action}
    </div>
  )
}

export function EmptyState({ icon, title, children }: { icon: ReactNode; title: string; children?: ReactNode }) {
  return (
    <div className="grid justify-items-center gap-2 rounded-lg border border-dashed px-6 py-12 text-center">
      <span className="grid size-11 place-items-center rounded-lg bg-muted text-foreground">{icon}</span>
      <h2 className="mt-1 font-semibold">{title}</h2>
      <div className="grid justify-items-center gap-4 text-sm text-muted-foreground">{children}</div>
    </div>
  )
}
