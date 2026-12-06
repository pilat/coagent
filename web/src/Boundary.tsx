import { Component, type ReactNode } from "react";

type Props = { fallback: ReactNode; reset?: unknown; children?: ReactNode };

/** Renders `fallback` in place of a subtree that threw while rendering; a new `reset` value tries the subtree again. */
export class Boundary extends Component<Props, { failed: boolean }> {
  state = { failed: false };

  static getDerivedStateFromError() {
    return { failed: true };
  }

  componentDidUpdate(prev: Props) {
    if (this.state.failed && !Object.is(prev.reset, this.props.reset)) this.setState({ failed: false });
  }

  render() {
    return this.state.failed ? this.props.fallback : this.props.children;
  }
}
