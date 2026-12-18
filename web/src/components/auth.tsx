import type { ReactNode } from "react"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { ThemeToggle } from "@/components/theme"
import { Logo } from "@/components/shared"
import { cn } from "@/lib/utils"

// AuthLayout frames sign-in, sign-up and reset pages as a centered card column.
export function AuthLayout({ children, wide }: { children: ReactNode; wide?: boolean }) {
  return (
    <main className="relative flex min-h-svh flex-col items-center justify-start px-4 pt-16 pb-10 sm:justify-center sm:pt-10">
      <ThemeToggle className="absolute top-4 right-4" />
      <div className={cn("grid w-full gap-6", wide ? "max-w-md" : "max-w-sm")}>
        <a href="/" className="flex items-center justify-center gap-2.5 text-lg font-semibold tracking-tight">
          <Logo className="size-8" />
          DroidPier
        </a>
        {children}
      </div>
    </main>
  )
}

export function AuthCard({ icon, title, description, header, children }: {
  icon?: ReactNode
  title: string
  description?: ReactNode
  header?: ReactNode
  children: ReactNode
}) {
  return (
    <Card className="gap-6 py-6 shadow-none">
      <CardHeader className="gap-1">
        {icon && <span className="mb-2 grid size-10 place-items-center rounded-full border bg-muted/50 text-muted-foreground [&>svg]:size-4">{icon}</span>}
        <CardTitle className="text-xl tracking-tight">{title}</CardTitle>
        {description && <CardDescription className="leading-relaxed">{description}</CardDescription>}
        {header}
      </CardHeader>
      <CardContent>{children}</CardContent>
    </Card>
  )
}
