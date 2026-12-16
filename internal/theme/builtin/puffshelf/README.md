# Puffshelf

Wooden shelves of spines you can read, with decorations standing on them. Built on the built-in Retro
Shelf theme (`library = "retro-shelf"`), so `theme.toml` only sets what differs.

Built in: pick **puffshelf** under **Theme**. To change it, copy this folder into your themes folder; a copy
there wins over the built-in.

```
puffshelf/
├── theme.toml
└── decor/
    ├── plant.png   a potted plant
    └── robot.png   a toy robot
```

Add your own decorations by dropping transparent PNGs into `decor/` and listing them in `[shelf] decor`, one
per shelf in turn (`""` leaves a shelf bare).

Credits: the decorations were drawn for this theme.
