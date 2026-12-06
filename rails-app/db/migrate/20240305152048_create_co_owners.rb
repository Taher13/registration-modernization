class CreateCoOwners < ActiveRecord::Migration[7.1]
  def change
    create_table :co_owners do |t|
      t.references :deal, null: false, foreign_key: true
      t.string :full_name, null: false
      t.string :driver_licence_number
      t.integer :position, null: false, default: 1
      t.timestamps
    end
  end
end
