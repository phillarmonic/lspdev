export interface Shape {
  area(): number;
}

export class Circle implements Shape {
  constructor(public readonly radius: number) {}

  area(): number {
    return Math.PI * this.radius * this.radius;
  }
}

export class Rect implements Shape {
  constructor(
    public readonly width: number,
    public readonly height: number,
  ) {}

  area(): number {
    return this.width * this.height;
  }
}

export function total(...shapes: Shape[]): number {
  return shapes.reduce((sum, s) => sum + s.area(), 0);
}
