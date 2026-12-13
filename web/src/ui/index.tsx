// Bootstrap を使うのはこのフォルダーの中だけ。
import "bootstrap/dist/css/bootstrap.min.css";
import { useId, type ChangeEvent, type ReactNode } from "react";
import { Alert, Badge, Button, Container, Form, Table } from "react-bootstrap";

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
}) {
  return (
    <Form.Control
      size="sm"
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
