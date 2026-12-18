import { useEffect, useState } from "react"
import { Monitor, Moon, Sun } from "lucide-react"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"

type Choice = "light" | "dark" | "system"

const storageKey = "droidpier:theme"
const query = "(prefers-color-scheme: dark)"

function readChoice(): Choice {
  const saved = window.localStorage.getItem(storageKey)
  return saved === "light" || saved === "dark" ? saved : "system"
}

function apply(choice: Choice) {
  const dark = choice === "dark" || (choice === "system" && window.matchMedia(query).matches)
  document.documentElement.classList.toggle("dark", dark)
}

function useTheme() {
  const [choice, setChoice] = useState<Choice>(readChoice)
  useEffect(() => {
    apply(choice)
    if (choice === "system") window.localStorage.removeItem(storageKey)
    else window.localStorage.setItem(storageKey, choice)
    if (choice !== "system") return
    const media = window.matchMedia(query)
    const update = () => apply("system")
    media.addEventListener("change", update)
    return () => media.removeEventListener("change", update)
  }, [choice])
  return [choice, setChoice] as const
}

// ThemeRadio is the theme choice inside an open dropdown menu.
export function ThemeRadio() {
  const [choice, setChoice] = useTheme()
  return (
    <DropdownMenuRadioGroup value={choice} onValueChange={(value) => setChoice(value as Choice)}>
      <DropdownMenuRadioItem value="light"><Sun aria-hidden="true" /> 라이트</DropdownMenuRadioItem>
      <DropdownMenuRadioItem value="dark"><Moon aria-hidden="true" /> 다크</DropdownMenuRadioItem>
      <DropdownMenuRadioItem value="system"><Monitor aria-hidden="true" /> 시스템 설정</DropdownMenuRadioItem>
    </DropdownMenuRadioGroup>
  )
}

export function ThemeToggle({ className }: { className?: string }) {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant="ghost" size="icon" className={className} aria-label="테마 선택">
          <Sun className="dark:hidden" aria-hidden="true" />
          <Moon className="hidden dark:block" aria-hidden="true" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        <ThemeRadio />
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
