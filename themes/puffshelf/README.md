# Puffshelf

Wooden shelves of spines you can read, with decorations standing on them. Built on the built-in Retro
Shelf theme (`library = "retro-shelf"`), so `theme.toml` only sets what differs.

Pick it like any user theme: add the repo's `themes/` folder under **Settings → Extra theme folders**, or
copy this folder into your themes folder.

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
