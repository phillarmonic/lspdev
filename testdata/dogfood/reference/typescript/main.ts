import { Circle, Rect, total } from "./shapes";

const shapes = [new Circle(1), new Rect(2, 3)];
export const describe = (): string => `total area ${total(...shapes).toFixed(2)}`;
