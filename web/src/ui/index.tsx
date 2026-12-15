// Bootstrap を使うのはこのフォルダーの中だけ。
import "bootstrap/dist/css/bootstrap.min.css";
import { useId, type ChangeEvent, type ReactNode } from "react";
import { Link } from "react-router-dom";
import { Alert, Badge, Button, Container, Form, InputGroup, Nav, Table } from "react-bootstrap";

export function Page({ title, children }: { title: string; children: ReactNode }) {
  return (
    <Container className="py-4">
      <h1 className="h3 mb-3">{title}</h1>
      {children}
    </Container>
  );
}

export function ActionButton(props: {
  label: string;
  onClick: () => void;
  disabled?: boolean;
  variant?: "primary" | "secondary" | "danger";
  small?: boolean;
}) {
  return (
    <Button
      variant={props.variant ?? "primary"}
      size={props.small ? "sm" : undefined}
      className="text-nowrap"
      disabled={props.disabled}
      onClick={props.onClick}
    >
      {props.label}
    </Button>
  );
}

export function TextInput(props: {
  label: string;
  value: string;
  onChange: (v: string) => void;
  type?: "text" | "password";
  placeholder?: string;
}) {
  return (
    <Form.Control
      size="sm"
      type={props.type ?? "text"}
      placeholder={props.placeholder ?? props.label}
      aria-label={props.label}
      value={props.value}
      onChange={(e: ChangeEvent<HTMLInputElement>) => props.onChange(e.target.value)}
    />
  );
}

export function SelectInput(props: {
  label: string;
  value: string;
  options: string[];
  onChange: (v: string) => void;
}) {
  return (
    <Form.Select
      size="sm"
      aria-label={props.label}
      value={props.value}
      onChange={(e: ChangeEvent<HTMLSelectElement>) => props.onChange(e.target.value)}
    >
      {props.options.map((o) => (
        <option key={o} value={o}>
          {o}
        </option>
      ))}
    </Form.Select>
  );
}

export function ErrorNotice({ message }: { message: string }) {
  return <Alert variant="danger">{message}</Alert>;
}

export type Tone = "success" | "danger" | "primary" | "secondary" | "warning";

export function StatusBadge({ label, tone }: { label: string; tone: Tone }) {
  return <Badge bg={tone}>{label}</Badge>;
}

export function DataTable({ children }: { children: ReactNode }) {
  return (
    <Table bordered size="sm" className="align-middle">
      {children}
    </Table>
  );
}

export function FileInput(props: { label: string; accept: string; disabled?: boolean; onFile: (file: File) => void }) {
  const id = useId();
  return (
    <Form.Group className="mb-3" controlId={id}>
      <Form.Label className="small mb-1">{props.label}</Form.Label>
      <Form.Control
        type="file"
        size="sm"
        accept={props.accept}
        disabled={props.disabled}
        onChange={(e: ChangeEvent<HTMLInputElement>) => {
          const file = e.target.files?.[0];
          if (file) props.onFile(file);
          e.target.value = "";
        }}
      />
    </Form.Group>
  );
}

export function ChoiceSelect(props: {
  label: string;
  value: string;
  options: Array<{ value: string; label: string }>;
  disabled?: boolean;
  onChange: (v: string) => void;
}) {
  return (
    <InputGroup size="sm">
      <InputGroup.Text>{props.label}</InputGroup.Text>
      <Form.Select
        aria-label={props.label}
        value={props.value}
        disabled={props.disabled}
        onChange={(e: ChangeEvent<HTMLSelectElement>) => props.onChange(e.target.value)}
      >
        {props.options.map((o) => (
          <option key={o.value} value={o.value}>
            {o.label}
          </option>
        ))}
      </Form.Select>
    </InputGroup>
  );
}

export function NavBar({ items }: { items: Array<{ to: string; label: string }> }) {
  return (
    <Nav className="border-bottom px-3">
      {items.map((i) => (
        <Link key={i.to} to={i.to} className="nav-link">
          {i.label}
        </Link>
      ))}
    </Nav>
  );
}

export function TextLink({ to, label }: { to: string; label: string }) {
  return <Link to={to}>{label}</Link>;
}

export function WarningNotice({ children }: { children: ReactNode }) {
  return <Alert variant="warning">{children}</Alert>;
}

export function TableRow({ children, tone }: { children: ReactNode; tone?: "danger" }) {
  return <tr className={tone ? `table-${tone}` : undefined}>{children}</tr>;
}

export function MutedText({ children }: { children: ReactNode }) {
  return <p className="text-muted">{children}</p>;
}
