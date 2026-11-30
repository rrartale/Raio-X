import { Component, type ErrorInfo, type ReactNode } from "react";
import { Button, Result, Typography } from "antd";

interface Props { name: string; children: ReactNode }
interface State { error: Error | null }

/**
 * Se uma tela der erro ao desenhar, só ela mostra o aviso: o menu e as outras
 * telas continuam funcionando (sem isso, a janela inteira ficaria branca).
 */
export class ErrorBoundary extends Component<Props, State> {
  state: State = { error: null };

  static getDerivedStateFromError(error: Error): State {
    return { error };
  }

  componentDidCatch(error: Error, info: ErrorInfo) {
    console.error("Erro na tela " + this.props.name + ":", error, info.componentStack);
  }

  render() {
    const { error } = this.state;
    if (!error) return this.props.children;
    return (
      <Result status="warning" title={"A tela “" + this.props.name + "” encontrou um erro"}
        subTitle="Nada foi alterado no seu computador. As outras telas continuam funcionando normalmente."
        extra={[
          <Button key="retry" type="primary" onClick={() => this.setState({ error: null })}>Tentar de novo</Button>,
          <Button key="reload" onClick={() => window.location.reload()}>Recarregar o Raio-X</Button>,
        ]}>
        <Typography.Paragraph type="secondary" copyable={{ text: String(error?.stack || error) }} style={{ marginBottom: 0 }}>
          Detalhe técnico (para relatar o problema): <span className="mono">{error.message || String(error)}</span>
        </Typography.Paragraph>
      </Result>
    );
  }
}
