import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Details, FormCard, InputField, PostForm, PublicKeyField } from "@/components/shared"
import type { Account } from "@/page"

const passwordHelp = "12~72바이트를 입력하세요."

export function ManageUsers({ users, csrf }: { users: Account[]; csrf: string }) {
  return (
    <div className="grid items-start gap-4 lg:grid-cols-2">
      <FormCard title="사용자 추가" description="멤버 계정을 만들고 필요하면 공개 키를 등록합니다.">
        <PostForm action="/users/add" csrf={csrf} className="grid gap-4">
          <InputField name="username" label="사용자 이름" autoComplete="off" required />
          <InputField name="display_name" label="표시 이름" />
          <InputField name="password" label="비밀번호" type="password" autoComplete="new-password" hint={passwordHelp} required />
          <PublicKeyField optional />
          <Button type="submit" className="justify-self-start">사용자 추가</Button>
        </PostForm>
      </FormCard>
      <div className="grid gap-3">
        {users.length === 0 && (
          <Card className="border-dashed bg-transparent shadow-none">
            <CardContent className="text-sm text-muted-foreground">아직 추가된 멤버가 없습니다.</CardContent>
          </Card>
        )}
        {users.map((user) => (
          <Card key={user.Username} className="min-w-0 gap-4 py-4">
            <CardHeader className="grid-cols-[minmax(0,1fr)_auto] px-4">
              <div className="min-w-0">
                <CardTitle><h3 className="break-words">{user.DisplayName}</h3></CardTitle>
                <CardDescription className="mt-1 break-words">@{user.Username} · {user.HasKey ? "공개 키 등록됨" : "공개 키 없음"}</CardDescription>
              </div>
              <Badge variant={user.Disabled ? "outline" : "secondary"}>{user.Disabled ? "비활성" : "활성"}</Badge>
            </CardHeader>
            <CardContent className="grid gap-3 px-4">
              <PostForm action="/users/state" csrf={csrf} hidden={{ username: user.Username, action: user.Disabled ? "enable" : "disable" }}>
                <Button type="submit" variant="outline" size="sm">{user.Disabled ? "계정 활성화" : "계정 비활성화"}</Button>
              </PostForm>
              <Details title="비밀번호 재설정">
                <PostForm action="/users/password" csrf={csrf} hidden={{ username: user.Username }} className="grid gap-3">
                  <InputField name="password" label="새 비밀번호" type="password" autoComplete="new-password" hint={passwordHelp} required />
                  <Button type="submit" variant="outline" className="justify-self-start">비밀번호 변경</Button>
                </PostForm>
              </Details>
              <Details title="ADB 공개 키 변경">
                <PostForm action="/users/key" csrf={csrf} hidden={{ username: user.Username }} className="grid gap-3">
                  <PublicKeyField />
                  <Button type="submit" variant="outline" className="justify-self-start">공개 키 저장</Button>
                </PostForm>
              </Details>
            </CardContent>
          </Card>
        ))}
      </div>
    </div>
  )
}

export function MyAccount({ user, csrf }: { user: Account; csrf: string }) {
  return (
    <div className="grid items-start gap-4 lg:grid-cols-2">
      <FormCard title="ADB 공개 키" description={user.HasKey ? "공개 키가 등록되어 있습니다." : "아직 등록된 공개 키가 없습니다."}>
        <PostForm action="/account/key" csrf={csrf} className="grid gap-4">
          <PublicKeyField />
          <Button type="submit" variant="outline" className="justify-self-start">공개 키 저장</Button>
        </PostForm>
      </FormCard>
      <FormCard title="비밀번호 변경" description="변경한 뒤에는 새 비밀번호로 다시 로그인합니다.">
        <PostForm action="/account/password" csrf={csrf} className="grid gap-4">
          <InputField name="current_password" label="현재 비밀번호" type="password" autoComplete="current-password" required />
          <InputField name="password" label="새 비밀번호" type="password" autoComplete="new-password" hint={passwordHelp} required />
          <Button type="submit" variant="outline" className="justify-self-start">비밀번호 변경</Button>
        </PostForm>
      </FormCard>
    </div>
  )
}
