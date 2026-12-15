import { useId, type ComponentProps, type ReactNode } from "react"
import { Cable, CheckCircle2, ChevronDown, CircleAlert, Info } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/components/ui/collapsible"
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Textarea } from "@/components/ui/textarea"
import { cn } from "@/lib/utils"

export function Brand({ inverted = false }: { inverted?: boolean }) {
  return (
    <a href="/" className="inline-flex w-fit items-center gap-2 rounded-md font-semibold tracking-tight">
      <span className={cn("grid size-8 place-items-center rounded-lg", inverted ? "bg-primary-foreground text-primary" : "bg-primary text-primary-foreground")}>
        <Cable className="size-4" aria-hidden="true" />
      </span>
      <span className="text-base">DroidPier</span>
    </a>
  )
}

type PostFormProps = {
  action: string
  csrf: string
  hidden?: Record<string, string>
  className?: string
  children: ReactNode
}

export function PostForm({ action, csrf, hidden, className, children }: PostFormProps) {
  return (
    <form action={action} method="post" className={className}>
      <input type="hidden" name="csrf" value={csrf} />
      {Object.entries(hidden ?? {}).map(([name, value]) => (
        <input key={name} type="hidden" name={name} value={value} />
      ))}
      {children}
    </form>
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
        placeholder="adbkey.pub 내용 붙여넣기"
      />
      <p id={`${id}-hint`} className="text-xs leading-relaxed text-muted-foreground">
        {optional ? "나중에 내 계정에서 등록할 수 있습니다." : "공개 키만 입력하세요. 비워서 저장하면 등록된 키를 지웁니다."}
      </p>
    </div>
  )
}

export function Message({
  kind,
  title,
  children,
}: {
  kind: "info" | "success" | "error"
  title?: string
  children: ReactNode
}) {
  const Icon = { info: Info, success: CheckCircle2, error: CircleAlert }[kind]
  return (
    <Alert variant={kind === "error" ? "destructive" : "default"} role={kind === "error" ? "alert" : "status"}>
      <Icon aria-hidden="true" />
      {title && <AlertTitle>{title}</AlertTitle>}
      <AlertDescription className="break-words">{children}</AlertDescription>
    </Alert>
  )
}

export function FormCard({
  title,
  description,
  children,
}: {
  title: string
  description: string
  children: ReactNode
}) {
  return (
    <Card>
      <CardHeader>
        <CardTitle><h3 className="text-base">{title}</h3></CardTitle>
        <CardDescription>{description}</CardDescription>
      </CardHeader>
      <CardContent>{children}</CardContent>
    </Card>
  )
}

export function Details({ title, children }: { title: string; children: ReactNode }) {
  return (
    <Collapsible className="group/details border-t pt-3">
      <CollapsibleTrigger asChild>
        <Button variant="ghost" size="sm" className="w-full justify-between px-2">
          {title}
          <ChevronDown className="transition-transform group-data-[state=open]/details:rotate-180" aria-hidden="true" />
        </Button>
      </CollapsibleTrigger>
      <CollapsibleContent className="px-2 pt-4">{children}</CollapsibleContent>
    </Collapsible>
  )
}
